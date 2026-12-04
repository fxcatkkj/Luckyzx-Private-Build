"""Build the two local embed packages from tracked Rust source and pinned Agility SDK."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import urllib.request
import zipfile

BASE = Path(__file__).resolve().parents[1]
ROOT = BASE.parent
PACKAGES = BASE / 'packages'
SDK_URL = ('https://api.nuget.org/v3-flatcontainer/microsoft.direct3d.d3d12/'
           '1.620.2/microsoft.direct3d.d3d12.1.620.2.nupkg')
SDK_HASH = '70489669c2bbeaf318b62d72b0ac3e753d521387bfc848c9763791c4e920bfcc'
SOURCE_ROOTS = {'apps', 'crates', 'xtask', '.cargo'}
SOURCE_FILES = {
    'Cargo.toml', 'Cargo.lock', 'rust-toolchain.toml', '.darner-root',
    'LICENSE', 'CREDITS.md', 'README.md', 'bindings.ini', 'luckyzx.example.toml',
    'scripts/get-amd-fsr.ps1', 'scripts/get-d3d12.ps1',
    'scripts/get-mfg-unlocker.ps1', 'scripts/get-nvidia-sdks.ps1',
    'scripts/play-nvidia.ps1',
}
RUST_INCLUDE = re.compile(r'\binclude_(?:str|bytes)!\s*\(\s*"([^"\n]+)"')


def write(archive, name, data):
    entry = zipfile.ZipInfo(name, (2026, 12, 3, 0, 0, 0))
    entry.compress_type = zipfile.ZIP_DEFLATED
    archive.writestr(entry, data)


def source_paths():
    tracked = set(subprocess.check_output(['git', '-C', str(ROOT), 'ls-files', '-z']).decode('utf-8').split('\0'))
    names = SOURCE_FILES | {name for name in tracked if name.split('/')[0] in SOURCE_ROOTS}
    for name in sorted(names):
        path = ROOT / name
        if name not in tracked or not path.is_file() or path.is_symlink():
            raise SystemExit('Fonte ausente ou imprópria: ' + name)
        if path.suffix != '.rs':
            continue
        # Cargo resolves literal includes relative to the source file, even in tests.
        for relative in RUST_INCLUDE.findall(path.read_text(encoding='utf-8')):
            dependency = (path.parent / relative).resolve()
            if not dependency.is_relative_to(ROOT) or dependency.relative_to(ROOT).as_posix() not in names:
                raise SystemExit(f'Arquivo exigido na compilação fora do pacote: {relative} ({name})')
    return sorted(names)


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

    names = source_paths()
    with zipfile.ZipFile(PACKAGES / 'luckyzx-source.zip', 'w') as source:
        for name in names:
            write(source, 'luckyzx-runtime/' + name, (ROOT / name).read_bytes())
    with zipfile.ZipFile(sdk) as original, zipfile.ZipFile(PACKAGES / 'dependencies.zip', 'w') as dependencies:
        write(dependencies, 'D3D12/D3D12Core.dll', original.read('build/native/bin/x64/D3D12Core.dll'))
        write(dependencies, 'LICENSE-Agility.txt', original.read('LICENSE.txt'))
        write(dependencies, 'lucky.ico', (BASE / 'web/media/lucky.ico').read_bytes())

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
