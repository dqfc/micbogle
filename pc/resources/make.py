#!/usr/bin/env python3
"""Packs app.ico and app.manifest into ../rsrc_windows_amd64.syso, which `go build`
links into the exe by itself. Only needed again if either of them changes."""
import pathlib
import struct

here = pathlib.Path(__file__).parent
ico = (here / "app.ico").read_bytes()
RT_ICON, RT_GROUP_ICON, RT_MANIFEST = 3, 14, 24

icons, group = {}, ico[:6]
for i in range(struct.unpack_from("<H", ico, 4)[0]):
    entry = ico[6 + 16 * i:22 + 16 * i]
    size, offset = struct.unpack_from("<II", entry, 8)
    icons[i + 1] = ico[offset:offset + size]
    group += entry[:12] + struct.pack("<H", i + 1)
types = {
    RT_ICON: icons,
    RT_GROUP_ICON: {1: group},
    RT_MANIFEST: {1: (here / "app.manifest").read_bytes()},
}

# Three levels of directory (type, id, language), then data entries, then data.
def directory(entries):
    return struct.pack("<IIHHHH", 0, 0, 0, 0, 0, len(entries)) + b"".join(
        struct.pack("<II", *e) for e in entries)

def dir_size(n):
    return 16 + 8 * n

SUBDIR = 0x80000000
leaves = [(t, i) for t in types for i in types[t]]
id_at = dir_size(len(types))
lang_at = id_at + sum(dir_size(len(ids)) for ids in types.values())
entry_at = lang_at + dir_size(1) * len(leaves)
data_at = entry_at + 16 * len(leaves)

top, ids_out, at = [], b"", id_at
for t, ids in types.items():
    top.append((t, SUBDIR | at))
    block = directory([(i, SUBDIR | lang_at + dir_size(1) * leaves.index((t, i))) for i in ids])
    ids_out += block
    at += len(block)
langs = b"".join(directory([(0x409, entry_at + 16 * n)]) for n in range(len(leaves)))
entries, data, relocations = b"", b"", b""
for n, (t, i) in enumerate(leaves):
    blob = types[t][i]
    entries += struct.pack("<IIII", data_at + len(data), len(blob), 0, 0)
    relocations += struct.pack("<IIH", entry_at + 16 * n, 0, 3)  # IMAGE_REL_AMD64_ADDR32NB
    data += blob + b"\0" * (-len(blob) % 8)
section = directory(top) + ids_out + langs + entries + data

raw = 20 + 40
header = struct.pack("<HHIIIHH", 0x8664, 1, 0, raw + len(section) + len(relocations), 1, 0, 0)
section_header = struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(section), raw,
                             raw + len(section), 0, len(leaves), 0, 0x40000040)
symbol = struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
(here.parent / "rsrc_windows_amd64.syso").write_bytes(
    header + section_header + section + relocations + symbol + struct.pack("<I", 4))
