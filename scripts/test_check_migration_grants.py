import importlib.util
import tempfile
import unittest
from pathlib import Path

checker_path = Path(__file__).with_name("check-migration-grants.py")
checker_spec = importlib.util.spec_from_file_location("migration_grant_checker", checker_path)
checker = importlib.util.module_from_spec(checker_spec)
assert checker_spec is not None and checker_spec.loader is not None
checker_spec.loader.exec_module(checker)
check = checker.check


class MigrationGrantCheckTest(unittest.TestCase):
    def check_sql(self, sql: str) -> list[str]:
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "V47__new_table.sql"
            path.write_text(sql, encoding="utf-8")
            return check(Path(directory), 46)

    def test_explicit_grants_for_both_runtime_roles_pass(self) -> None:
        errors = self.check_sql(
            "CREATE TABLE public.new_table (id uuid);"
            "GRANT SELECT ON TABLE public.new_table TO bflow_go_ro;"
            "GRANT SELECT, INSERT ON TABLE public.new_table TO bflow_go_rw;"
        )
        self.assertEqual(errors, [])

    def test_default_read_grant_and_explicit_write_grant_pass(self) -> None:
        errors = self.check_sql(
            "ALTER DEFAULT PRIVILEGES FOR ROLE bflow_owner IN SCHEMA public "
            "GRANT SELECT ON TABLES TO bflow_go_ro;"
            "CREATE TABLE new_table (id uuid);"
            "GRANT SELECT, INSERT ON TABLE new_table TO bflow_go_rw;"
        )
        self.assertEqual(errors, [])

    def test_missing_write_grant_fails(self) -> None:
        errors = self.check_sql(
            "CREATE TABLE new_table (id uuid);"
            "GRANT SELECT ON TABLE new_table TO bflow_go_ro;"
        )
        self.assertEqual(len(errors), 1)
        self.assertIn("bflow_go_rw", errors[0])

    def test_default_read_grant_after_create_does_not_pass(self) -> None:
        errors = self.check_sql(
            "CREATE TABLE new_table (id uuid);"
            "GRANT SELECT, INSERT ON TABLE new_table TO bflow_go_rw;"
            "ALTER DEFAULT PRIVILEGES FOR ROLE bflow_owner IN SCHEMA public "
            "GRANT SELECT ON TABLES TO bflow_go_ro;"
        )
        self.assertEqual(len(errors), 1)
        self.assertIn("bflow_go_ro", errors[0])

    def test_quoted_table_and_role_names_pass(self) -> None:
        errors = self.check_sql(
            'CREATE TABLE public."new_table" (id uuid);'
            'GRANT SELECT ON TABLE public."new_table" TO "bflow_go_ro";'
            'GRANT SELECT, INSERT ON TABLE public."new_table" TO "bflow_go_rw";'
        )
        self.assertEqual(errors, [])


if __name__ == "__main__":
    unittest.main()
