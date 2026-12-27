package com.tcgp.controlplane.api;

import static org.assertj.core.api.Assertions.assertThat;

import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;
import tools.jackson.databind.ObjectMapper;

/** G2-25 / STD-BE-001 §9：持久化幂等结果支持重启/跨副本重放与摘要冲突拒绝。 */
class IdempotencyFilterPersistentStoreTest {

    private static final String TENANT = UUID.randomUUID().toString();
    private static final String REGION = UUID.randomUUID().toString();

    @Test
    void replaysPersistedResultAfterNewFilterInstanceAndRejectsFingerprintConflict() throws Exception {
        InMemoryStore store = new InMemoryStore();
        IdempotencyFilter first = new IdempotencyFilter(new ObjectMapper());
        first.setIdempotencyStore(store);

        MockHttpServletRequest create = request("{\"name\":\"rule-a\"}");
        MockHttpServletResponse firstResponse = new MockHttpServletResponse();
        first.doFilter(create, firstResponse, (req, res) -> {
            jakarta.servlet.http.HttpServletResponse http =
                    (jakarta.servlet.http.HttpServletResponse) res;
            http.setStatus(201);
            http.setContentType("application/json");
            http.getWriter().write("{\"id\":\"r-1\"}");
        });
        assertThat(firstResponse.getStatus()).isEqualTo(201);
        assertThat(firstResponse.getContentAsString()).isEqualTo("{\"id\":\"r-1\"}");
        assertThat(store.values).hasSize(1);

        // 模拟进程重启/其他副本：新过滤器实例共享持久化存储，应直接重放首次结果。
        IdempotencyFilter restarted = new IdempotencyFilter(new ObjectMapper());
        restarted.setIdempotencyStore(store);
        MockHttpServletRequest replayRequest = request("{\"name\":\"rule-a\"}");
        MockHttpServletResponse replayResponse = new MockHttpServletResponse();
        restarted.doFilter(replayRequest, replayResponse, (req, res) -> {
            throw new AssertionError("duplicate request must not re-enter controller");
        });
        assertThat(replayResponse.getStatus()).isEqualTo(201);
        assertThat(replayResponse.getHeader("Idempotency-Replayed")).isEqualTo("true");
        assertThat(replayResponse.getContentAsString()).isEqualTo("{\"id\":\"r-1\"}");

        // 同一幂等键不同请求摘要必须 409，不得返回首次结果。
        MockHttpServletRequest conflictRequest = request("{\"name\":\"rule-b\"}");
        MockHttpServletResponse conflictResponse = new MockHttpServletResponse();
        restarted.doFilter(conflictRequest, conflictResponse, (req, res) -> {
            throw new AssertionError("conflict request must not re-enter controller");
        });
        assertThat(conflictResponse.getStatus()).isEqualTo(409);
        assertThat(conflictResponse.getContentAsString()).contains("CONFLICT_409");
    }

    private static MockHttpServletRequest request(String body) {
        MockHttpServletRequest request = new MockHttpServletRequest("POST", "/api/v1/rules");
        request.addHeader("Idempotency-Key", "idem-restart-1");
        request.addHeader("X-Tenant-Id", TENANT);
        request.addHeader("X-Region-Id", REGION);
        request.addHeader("X-User-Id", "operator-1");
        request.setContentType("application/json");
        request.setContent(body.getBytes(StandardCharsets.UTF_8));
        return request;
    }

    private static final class InMemoryStore implements IdempotencyStore {
        private final Map<String, StoredResponse> values = new ConcurrentHashMap<>();

        @Override
        public Optional<StoredResponse> find(Key key) {
            return Optional.ofNullable(values.get(id(key)));
        }

        @Override
        public void save(Key key, StoredResponse response) {
            values.put(id(key), response);
        }

        @Override
        public void delete(Key key) {
            values.remove(id(key));
        }

        private static String id(Key key) {
            return String.join(
                    "|",
                    key.tenantId(),
                    key.regionId(),
                    key.userId(),
                    key.method(),
                    key.path(),
                    key.idempotencyKey());
        }
    }
}
