"""Optional: derive unigram command frequencies from a pinned tldr-pages release.

tldr-pages content is CC BY 4.0. This script is not part of the default build; run it
manually and review the output before merging counts into the corpus.

    python -m mcli_training.fetch_tldr docker > /tmp/docker_tldr.txt
"""

from __future__ import annotations

import io
import re
import sys
import urllib.request
import zipfile

TLDR_RELEASE = "https://github.com/tldr-pages/tldr/releases/download/v2.3/tldr.zip"
EXAMPLE = re.compile(r"^`(.+)`$")


def commands_for(tool: str, url: str = TLDR_RELEASE) -> list[str]:
    with urllib.request.urlopen(url, timeout=30) as resp:  # noqa: S310 - pinned https URL
        data = resp.read()
    out: list[str] = []
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        for name in sorted(z.namelist()):
            if not name.startswith(("pages/common/", "pages/linux/")) or f"/{tool}" not in name:
                continue
            for line in z.read(name).decode().splitlines():
                m = EXAMPLE.match(line.strip())
                if m and m.group(1).startswith(tool + " "):
                    out.append(re.sub(r"\{\{([^}]+)\}\}", r"\1", m.group(1)))
    return out


if __name__ == "__main__":
    for c in commands_for(sys.argv[1]):
        print(c)
