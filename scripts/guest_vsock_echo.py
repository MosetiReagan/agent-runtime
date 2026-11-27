#!/usr/bin/env python3
"""Trusted M0 guest diagnostic. No shell/exec/file or host control operations.

Start from guest init; this is not the production authenticated guest agent.
"""
import re
import socket


def valid_challenge(data):
    return re.fullmatch(rb"agent-runtime-proof-v1 [0-9a-f]{32}\n", data) is not None


def main():
    with socket.socket(socket.AF_VSOCK, socket.SOCK_STREAM) as listener:
        listener.bind((socket.VMADDR_CID_ANY, 1024))
        listener.listen(4)
        while True:
            connection, _ = listener.accept()
            with connection:
                connection.settimeout(2)
                data = bytearray()
                try:
                    while len(data) < 128:
                        part = connection.recv(1)
                        if not part:
                            break
                        data.extend(part)
                        if part == b"\n":
                            break
                    if valid_challenge(bytes(data)):
                        connection.sendall(data)
                except OSError:
                    pass


if __name__ == "__main__":
    main()
