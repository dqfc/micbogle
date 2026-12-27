#!/usr/bin/env python3
"""Pretends to be a phone's gamepad, and checks which keys a running Micbogle
presses on Wayland. Needs to run as root, to read the keys."""
import re
import select
import socket
import struct
import time

EXPECTED = {  # button: KEY_ code on a US keyboard, from linux/input-event-codes.h
    "A": 45, "B": 44, "Select": 14, "Start": 28, "Right": 106,
    "Left": 105, "Up": 103, "Down": 108, "R": 31, "L": 30,
}
EVENT = struct.Struct("llHHi")

phone = socket.create_connection(("127.0.0.1", 48123), 5)
phone.sendall(b"MICB\x02\x04Test")
reply = phone.recv(1)
assert reply == b"K", f"Micbogle answered {reply}"
time.sleep(1)

devices = open("/proc/bus/input/devices").read().split("\n\n")
device = next(d for d in devices if 'Name="Micbogle"' in d)
keyboard = open("/dev/input/" + re.search(r"event\d+", device)[0], "rb", buffering=0)


def expect(*keys):
    seen = []
    while len(seen) < len(keys):
        assert select.select([keyboard], [], [], 2)[0], f"got {seen}, not {keys}"
        _, _, kind, code, value = EVENT.unpack(keyboard.read(EVENT.size))
        if kind == 1:
            seen.append((code, value))
    assert seen == list(keys), f"got {seen}, not {keys}"


for bit, (button, code) in enumerate(EXPECTED.items()):
    phone.sendall(struct.pack("<HH", 1 << bit, 0))
    expect((code, 1), (code, 0))
    print(button, "ok")
phone.sendall(struct.pack("<H", 1))
expect((45, 1))
phone.close()
expect((45, 0))
print("Let go after disconnecting: ok")
