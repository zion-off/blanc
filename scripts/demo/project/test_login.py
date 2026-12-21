import time
import unittest

import auth


class LoginTest(unittest.TestCase):
    def test_token_is_valid_right_after_login(self):
        token = auth.issue_token()
        time.sleep(0.9)
        self.assertTrue(auth.is_valid(token))

    def test_token_expires(self):
        token = auth.issue_token()
        time.sleep(1.1)
        self.assertFalse(auth.is_valid(token))


if __name__ == "__main__":
    unittest.main()
