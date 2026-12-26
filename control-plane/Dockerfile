FROM maven:3.10.2-eclipse-temurin-27 AS build
WORKDIR /workspace
# 构建上下文为仓库根目录：规则 DSL Schema 位于 contracts/rules，供编译期资源拷贝使用。
COPY control-plane/pom.xml .
COPY control-plane/src ./src
COPY contracts/rules /contracts/rules
RUN mvn -B -q -DskipTests package

FROM eclipse-temurin:26.0.2.1_1-jre-noble
# 发布前补齐 Ubuntu 安全更新（M2-06 Trivy 高危门禁），不安装/保留测试用 Pebble。
RUN apt-get update \
    && apt-get upgrade -y \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 app \
    && useradd --system --uid 10001 --gid app --home-dir /app --shell /usr/sbin/nologin app
WORKDIR /app
COPY --from=build --chown=app:app /workspace/target/*.jar /app/app.jar
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["java", "-jar", "/app/app.jar"]
