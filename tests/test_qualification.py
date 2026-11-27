import importlib.util
import pathlib
import socket
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]


def module(name):
    spec = importlib.util.spec_from_file_location(name, ROOT / "scripts" / (name + ".py"))
    value = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(value)
    return value


class ProofUnitTests(unittest.TestCase):
    def test_hash_known_vector(self):
        with tempfile.TemporaryDirectory() as d:
            p = pathlib.Path(d) / "artifact"
            p.write_bytes(b"abc")
            self.assertEqual(module("firecracker_proof").sha256(p), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")

    def test_bounded_line_reader(self):
        proof = module("firecracker_proof")
        a, b = socket.socketpair()
        with a, b:
            a.settimeout(1)
            b.sendall(b"OK 123\nnext")
            self.assertEqual(proof.read_line(a), b"OK 123\n")
            self.assertEqual(proof.exact_read(a, 4), b"next")

    def test_oversized_line_rejected(self):
        a, b = socket.socketpair()
        with a, b:
            a.settimeout(1)
            b.sendall(b"x" * 129)
            with self.assertRaises(ValueError):
                module("firecracker_proof").read_line(a)

    def test_premature_eof_rejected(self):
        a, b = socket.socketpair()
        with a, b:
            b.shutdown(socket.SHUT_WR)
            with self.assertRaises(ConnectionError):
                module("firecracker_proof").exact_read(a, 1)

    def test_guest_challenge_validation(self):
        valid = module("guest_vsock_echo").valid_challenge
        self.assertTrue(valid(b"agent-runtime-proof-v1 " + b"a" * 32 + b"\n"))
        for data in (b"", b"agent-runtime-proof-v2 " + b"a" * 32 + b"\n", b"x" * 100000):
            self.assertFalse(valid(data))

    def test_invalid_timeout(self):
        result = subprocess.run(["python3", str(ROOT / "scripts/firecracker_proof.py"), "--timeout", "0"], capture_output=True, text=True)
        self.assertEqual(result.returncode, 2)

    def test_real_scratch_storage_and_cleanup(self):
        with tempfile.TemporaryDirectory() as d:
            report = module("storage_probe").probe(d)
            self.assertTrue(report["base_unchanged"])
            self.assertTrue(report["corruption_detected"])
            self.assertEqual(list(pathlib.Path(d).iterdir()), [])


if __name__ == "__main__":
    unittest.main()
