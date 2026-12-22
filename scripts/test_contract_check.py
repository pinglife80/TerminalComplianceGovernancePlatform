import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import contract_check  # noqa: E402

SPEC_TEMPLATE = """\
openapi: 3.0.3
info:
  title: Test API
  version: 1.0.0
security:
  - cookieAuth: []
tags:
  - name: auth
paths:
  /api/v1/auth/login:
    get:
      operationId: startLogin
      tags: [auth]
      responses:
__RESPONSES__
components:
  securitySchemes:
    cookieAuth:
      type: apiKey
      in: cookie
      name: TCGP_SESSION
  responses:
    Invalid:
      description: invalid
      content:
        application/json:
          schema:
            $ref: "#/components/schemas/Error"
    Redirect:
      description: redirect
      headers:
__LOCATION_HEADER__
  schemas:
    Error:
      type: object
      required: [code, message, details, traceId, retryable]
      properties:
        code: {type: string}
        message: {type: string}
        details:
          type: array
          items:
            type: object
            required: [field, reason]
            properties:
              field: {type: string}
              reason: {type: string}
        traceId: {type: string}
        retryable: {type: boolean}
"""

REDIRECT_RESPONSE = (
    '        "302":\n'
    '          $ref: "#/components/responses/Redirect"\n'
)
ERROR_RESPONSE = (
    '        "400":\n'
    '          $ref: "#/components/responses/Invalid"\n'
)
LOCATION_HEADER = (
    "            Location:\n"
    "              required: true\n"
    "              schema:\n"
    "                type: string\n"
)
WRONG_HEADER = (
    "            X-Dummy:\n"
    "              schema:\n"
    "                type: string\n"
)


class ContractCheckRedirectTest(unittest.TestCase):
    def setUp(self) -> None:
        contract_check.errors.clear()
        contract_check.notes.clear()
        contract_check.seen_operation_ids.clear()

    def _check(self, responses: str, location_header: str) -> None:
        content = (
            SPEC_TEMPLATE.replace("__RESPONSES__", responses)
            .replace("__LOCATION_HEADER__", location_header)
        )
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        path = Path(directory.name) / "auth.yaml"
        path.write_text(content, encoding="utf-8")
        contract_check.check_openapi(path)

    def test_redirect_response_with_location_header_is_valid_success(self) -> None:
        self._check(REDIRECT_RESPONSE + ERROR_RESPONSE, LOCATION_HEADER)
        self.assertEqual(contract_check.errors, [])

    def test_redirect_response_without_location_header_fails(self) -> None:
        self._check(REDIRECT_RESPONSE + ERROR_RESPONSE, WRONG_HEADER)
        self.assertTrue(any("必须声明 Location" in error for error in contract_check.errors))

    def test_operation_without_success_status_fails(self) -> None:
        self._check(ERROR_RESPONSE, LOCATION_HEADER)
        self.assertTrue(any("缺少 2xx/3xx" in error for error in contract_check.errors))


if __name__ == "__main__":
    unittest.main()
