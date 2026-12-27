import pathlib
import unittest


TEMPLATE = (
    pathlib.Path(__file__).resolve().parents[2]
    / "frontend"
    / "nginx"
    / "default.conf.template"
)


class FrontendNginxHeadersTest(unittest.TestCase):
    def test_data_plane_example_enables_portal_feature_flags(self):
        example = (
            pathlib.Path(__file__).resolve().parents[2]
            / "deploy"
            / "compose"
            / "prod"
            / "data-plane.env.example"
        ).read_text(encoding="utf-8")
        for flag in [
            "LISTS_ENABLED=true",
            "AUTONOMY_ENABLED=true",
            "DATASOURCE_ENABLED=true",
            "AUDIT_ARCHIVE_ENABLED=true",
            "AUTONOMY_CONTROL_PLANE_URL=",
            "AUDIT_ARCHIVE_WORM_DIR=",
        ]:
            self.assertIn(flag, example)

    def test_security_headers_and_csp_reporting(self):
        text = TEMPLATE.read_text(encoding="utf-8")
        for header in [
            "X-Content-Type-Options",
            "X-Frame-Options",
            "Referrer-Policy",
            "Permissions-Policy",
            "Strict-Transport-Security",
            "Cross-Origin-Opener-Policy",
            "Cross-Origin-Resource-Policy",
            "Reporting-Endpoints",
            "Content-Security-Policy",
        ]:
            self.assertIn(f"add_header {header}", text)
        self.assertIn("max-age=63072000", text)
        self.assertIn("report-to csp-endpoint", text)
        self.assertIn("report-uri /csp-report", text)
        self.assertIn('location = /csp-report', text)
        self.assertIn("return 204;", text)

    def test_csp_does_not_allow_unsafe_eval_or_external_scripts(self):
        text = TEMPLATE.read_text(encoding="utf-8")
        self.assertNotIn("unsafe-eval", text)
        self.assertIn("script-src 'self'", text)
        self.assertIn("frame-ancestors 'none'", text)


if __name__ == "__main__":
    unittest.main()
