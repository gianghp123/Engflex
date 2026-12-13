import os
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import organize_toeic_storage


class ConnectTests(unittest.TestCase):
    def test_database_url_wins_over_db_env(self):
        env = {
            "DATABASE_URL": "postgresql://explicit/db",
            "DB_HOST": "localhost",
            "DB_NAME": "engflex",
        }
        with mock.patch.dict(os.environ, env, clear=True), mock.patch.object(
            organize_toeic_storage.psycopg, "connect"
        ) as connect:
            organize_toeic_storage.connect()
        connect.assert_called_once_with("postgresql://explicit/db")

    def test_db_env_used_without_database_url(self):
        env = {"DB_HOST": "localhost", "DB_NAME": "engflex"}
        with mock.patch.dict(os.environ, env, clear=True), mock.patch.object(
            organize_toeic_storage.psycopg, "connect"
        ) as connect:
            organize_toeic_storage.connect()
        connect.assert_called_once_with(
            host="localhost",
            port="5777",
            user="postgres",
            password="postgres",
            dbname="engflex",
        )

    def test_missing_config_raises(self):
        with mock.patch.dict(os.environ, {}, clear=True), self.assertRaises(SystemExit):
            organize_toeic_storage.connect()
