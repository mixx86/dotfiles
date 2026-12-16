#!/usr/bin/env python3

import sys

LIMIT = 80


def find_commas(text):
    result = []
    quote = None
    escaped = False

    for i, char in enumerate(text):
        if quote:
            if escaped:
                escaped = False
            elif char == "\\":
                escaped = True
            elif char == quote:
                quote = None
            continue

        if char in ('"', "'"):
            quote = char
        elif char == ",":
            result.append(i)

    return result


def format_line(line):
    text = line.rstrip("\n")

    if len(text) <= LIMIT:
        return [line]

    if not text.strip() or text.lstrip().startswith("#"):
        return [line]

    paren = text.find("(")
    if paren == -1:
        return [line]

    indent = " " * (paren + 1)
    result = []

    while len(text) > LIMIT:
        commas = find_commas(text)

        if not commas:
            break

        cut = None

        for pos in reversed(commas):
            left = text[:pos + 1].rstrip()
            right = text[pos + 1:].strip()

            if len(left) > LIMIT:
                continue

            # Si lo que viene después de la coma ya es demasiado
            # largo para una línea de continuación, cortamos aquí.
            candidate = indent + right

            if len(candidate) > LIMIT:
                cut = pos
                break

            # Si todo cabe razonablemente, usamos el corte más tardío.
            if cut is None:
                cut = pos

        if cut is None:
            break

        result.append(text[:cut + 1].rstrip())
        text = indent + text[cut + 1:].strip()

    result.append(text)

    return [part + "\n" for part in result]


def main():
    for line in sys.stdin:
        sys.stdout.writelines(format_line(line))


if __name__ == "__main__":
    main()
