"""Runs herd.test.mjs, the tests of the front page's dog. Run: python3 -m unittest discover -s scripts/site"""
import os
import shutil
import subprocess
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))


class HerdTest(unittest.TestCase):
    @unittest.skipUnless(shutil.which("node"), "needs node")
    def test_the_dog_in_a_page(self):
        run = subprocess.run(["node", "--test", os.path.join(HERE, "herd.test.mjs")], capture_output=True, text=True, timeout=120)
        self.assertEqual(run.returncode, 0, run.stdout + run.stderr)


if __name__ == "__main__":
    unittest.main()
