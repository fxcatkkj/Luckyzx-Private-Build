"""Build the two local embed packages from tracked Rust source and pinned Agility SDK."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import urllib.request
import zipfile

BASE = Path(__file__).resolve().parents[1]
ROOT = BASE.parent
PACKAGES = BASE / 'packages'
SDK_URL = ('https://api.nuget.org/v3-flatcontainer/microsoft.direct3d.d3d12/'
           '1.620.2/microsoft.direct3d.d3d12.1.620.2.nupkg')
SDK_HASH = '70489669c2bbeaf318b62d72b0ac3e753d521387bfc848c9763791c4e920bfcc'


def write(archive, name, data):
    entry = zipfile.ZipInfo(name, (2026, 12, 3, 0, 0, 0))
    entry.compress_type = zipfile.ZIP_DEFLATED
    archive.writestr(entry, data)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--sdk', type=Path)
    args = parser.parse_args()
    PACKAGES.mkdir(exist_ok=True)
    if args.sdk:
        sdk = args.sdk
    else:
        sdk = PACKAGES / 'agility620.nupkg'
        if not sdk.exists():
            request = urllib.request.Request(SDK_URL, headers={'User-Agent': 'Luckyzx Source Build'})
            with urllib.request.urlopen(request, timeout=90) as response:
                data = response.read(64 * 1024 * 1024 + 1)
            if hashlib.sha256(data).hexdigest() != SDK_HASH:
                raise SystemExit('O SHA-256 do SDK Microsoft não confere.')
            sdk.write_bytes(data)
    if hashlib.sha256(sdk.read_bytes()).hexdigest() != SDK_HASH:
        raise SystemExit('O SHA-256 do SDK Microsoft não confere.')

    names = subprocess.check_output(['git', '-C', str(ROOT), 'ls-files', '-z']).decode('utf-8').split('\0')
    included_roots = {'apps', 'crates', 'xtask', '.cargo'}
    included_names = {'Cargo.toml', 'Cargo.lock', 'rust-toolchain.toml', '.darner-root', 'LICENSE', 'CREDITS.md', 'README.md', 'bindings.ini'}
    with zipfile.ZipFile(PACKAGES / 'luckyzx-source.zip', 'w') as source:
        for name in sorted(set(names)):
            if name.split('/')[0] in included_roots or name in included_names:
                path = ROOT / name
                if not path.is_file() or path.is_symlink():
                    raise SystemExit('Fonte ausente ou imprópria: ' + name)
                write(source, 'luckyzx-runtime/' + name, path.read_bytes())
    with zipfile.ZipFile(sdk) as original, zipfile.ZipFile(PACKAGES / 'dependencies.zip', 'w') as dependencies:
        write(dependencies, 'D3D12/D3D12Core.dll', original.read('build/native/bin/x64/D3D12Core.dll'))
        write(dependencies, 'LICENSE-Agility.txt', original.read('LICENSE.txt'))

    catalog = {}
    for name in ('luckyzx-source', 'dependencies'):
        path = PACKAGES / (name + '.zip')
        with zipfile.ZipFile(path) as archive:
            files = {item.filename: {'sha256': hashlib.sha256(archive.read(item)).hexdigest(), 'bytes': item.file_size}
                     for item in archive.infolist()}
        catalog[name] = {'sha256': hashlib.sha256(path.read_bytes()).hexdigest(),
                         'bytes': path.stat().st_size, 'files': files}
    (PACKAGES / 'catalog.json').write_text(json.dumps(catalog, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    main()
