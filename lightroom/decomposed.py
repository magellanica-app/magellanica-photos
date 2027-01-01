#!/usr/bin/env python3
"""Writes Magellanica.lrplugin/Decomposed.lua, as Lightroom's SDK cannot normalize Unicode."""
import pathlib
import unicodedata


def quoted(text):
    return "".join(c if ord(c) < 128 else "".join(f"\\{b:03d}" for b in c.encode()) for c in text)


lines = [
    "-- Letters with marks and what they are made of (Unicode NFD), U+00C0 to U+1FFF and the Japanese",
    "-- syllables. Written by lightroom/decomposed.py.",
    "return {",
]
for code in [*range(0xC0, 0x2000), *range(0x3040, 0x3100)]:
    parts = unicodedata.normalize("NFD", chr(code))
    if parts != chr(code):
        lines.append(f"\t['{quoted(chr(code))}'] = '{quoted(parts)}',")
lines.append("}")
path = pathlib.Path(__file__).parent / "Magellanica.lrplugin" / "Decomposed.lua"
path.write_text("\n".join(lines) + "\n")
