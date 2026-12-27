"""Release gates for GitHub Actions. Run from a full repository checkout."""
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time

CONFIG = 'internal/buildinfo/release.json'
SLUG = 'mygo-music-xeu'
SOURCE = 'folia-stage-source-v0.8.2.tar.gz'
SOURCE_SHA = '57ec8adaf68fa67cfcc85bf7fbd7be2c7836232ef39ed0649ef7c38eef4b8403'
NUMBER = r'(?:0|[1-9][0-9]*)'
VERSION = re.compile(rf'{NUMBER}\.{NUMBER}\.{NUMBER}-0\.0\.([1-9][0-9]*)')
FLOOR = 18  # Already shipped before channel was introduced.


class Blocked(Exception):
    pass


def require(ok, reason):
    if not ok:
        raise Blocked(reason)


def unique(pairs):
    result = dict(pairs)
    require(len(result) == len(pairs), 'duplicate JSON key or checksum')
    return result


def parse(data):
    return json.loads(data, object_pairs_hook=unique)


def number(version):
    match = VERSION.fullmatch(version) if isinstance(version, str) else None
    require(match, 'expected X.Y.Z-0.0.N')
    return int(match[1])


def newer(version, old):
    # MyGo compares the base first. A higher N must not mask a downgrade.
    def base(v):
        return tuple(map(int, v.split('-')[0].split('.')))
    return number(version) > number(old) and base(version) >= base(old)


def notes(text, version):
    # Match MyGo ReleaseNotes: preserve inner whitespace and strip outer whitespace.
    sections = re.split(r'^## ', text.replace('\r\n', '\n'), flags=re.M)[1:]
    bodies = []
    for section in sections:
        title, _, body = section.partition('\n')
        if re.fullmatch(rf'\[{re.escape(version)}\](?: - [0-9]{{4}}-[0-9]{{2}}-[0-9]{{2}})?', title):
            bodies.append(body.strip())
    require(len(bodies) == 1, 'need one exact changelog section')
    lines = [line for line in bodies[0].split('\n') if line.strip()]
    require(1 <= len(lines) <= 5, 'expected 1-5 release notes')
    for line in lines:
        require(re.fullmatch(r'- \S.{0,59}', line) and re.search('[\u3400-\u9fff]', line),
                'expected short Chinese bullets (max 60 characters)')
    return bodies[0]


def decode(value, size):
    raw = base64.b64decode(value, validate=True)
    require(len(raw) == size and base64.b64encode(raw).decode() == value, 'invalid key or signature')
    return raw


def command(*args, data=None):
    return subprocess.run(args, input=data, capture_output=True, check=True).stdout


def verify_signature(key, signature, digest):
    # MyGo signs the raw 32-byte SHA-256 with Ed25519. Ubuntu ships OpenSSL 3.
    with tempfile.TemporaryDirectory(dir='.') as tmp:
        pub, sig, msg = (Path(tmp) / name for name in ('pub', 'sig', 'msg'))
        pub.write_bytes(bytes.fromhex('302a300506032b6570032100') + decode(key, 32))
        sig.write_bytes(decode(signature, 64))
        msg.write_bytes(bytes.fromhex(digest))
        command('openssl', 'pkeyutl', '-verify', '-pubin', '-keyform', 'DER', '-inkey', pub,
                '-rawin', '-in', msg, '-sigfile', sig)


def sha(path):
    h = hashlib.sha256()
    with path.open('rb') as f:
        for part in iter(lambda: f.read(1024 * 1024), b''):
            h.update(part)
    return h.hexdigest()


def checksums(path):
    pairs = []
    for line in path.read_text('ascii').splitlines():
        match = re.fullmatch(r'([a-f0-9]{64})  ([A-Za-z0-9_.-]+)', line)
        require(match, 'bad SHA256SUMS entry')
        pairs.append((match[2], match[1]))
    return unique(pairs)


def packages(root, config, body):
    version = config['version']
    base = 'https://github.com/' + config['repository'] + '/releases/download/v'
    files = {}
    sums = {}

    def add(path):
        require(path.is_file() and not path.is_symlink() and path.stat().st_size > 0,
                'missing or empty ' + path.name)
        digest = sha(path)
        require(path.name not in files or files[path.name][1] == digest, 'conflicting assets')
        files[path.name] = path, digest
        return digest

    require(add(root / SOURCE) == SOURCE_SHA, 'wrong lyric source')
    for platform, system, script in [('Windows', 'windows', 'install.ps1'), ('macOS', 'darwin', 'install.sh')]:
        folder = root / ('packages-' + platform)
        actual = {}
        for arch in ('amd64', 'arm64'):
            target = system + '-' + arch
            directory = folder / target
            installer = (f'{SLUG}-setup-{version}-{arch}.exe' if system == 'windows'
                         else f'{SLUG}-{version}-{arch}.dmg')
            for name in (script, installer):
                actual[name] = add(directory / name)
            manifest = directory / f'update-{target}.json'
            add(manifest)
            m = parse(manifest.read_bytes())
            require(m['version'] == version and m['notes'] == body, 'manifest version or notes mismatch')
            for prior in m.get('previous', []):
                old = prior['version']
                require(newer(version, old) and type(prior['size']) is int and prior['size'] > 0
                        and prior['url'] == f'{base}{old}/{SLUG}-{old}-{target}.tar.gz',
                        'wrong previous archive metadata')
                decode(prior['signature'], 64)
            signed = [(m, f'{SLUG}-{version}-{target}.tar.gz')]
            for delta in m.get('deltas', []):
                old = delta['from']
                require(newer(version, old), 'invalid delta base')
                signed.append((delta, f'{SLUG}-{old}-to-{version}-{target}.delta'))
            for entry, name in signed:
                path = directory / name
                require(name not in actual and entry['url'] == base + version + '/' + name,
                        'wrong or duplicate update URL')
                actual[name] = add(path)
                require(type(entry['size']) is int and entry['size'] == path.stat().st_size,
                        'wrong update size')
                verify_signature(config['updatePublicKey'], entry['signature'], actual[name])
            require({p.name for p in directory.iterdir()} == {installer, script, manifest.name,
                    *(name for _, name in signed)}, 'unexpected package files')
        require(checksums(folder / 'SHA256SUMS') == actual, 'package checksum mismatch')
        sums.update(actual)
    merged = root / 'SHA256SUMS'
    merged.write_text(''.join(f'{sums[k]}  {k}\n' for k in sorted(sums)), encoding='ascii')
    add(merged)
    return files


class GitHub:
    def __init__(self, repo):
        self.repo = repo

    def api(self, path, method='GET', payload=None):
        args = ['gh', 'api', 'repos/' + self.repo + '/' + path, '--method', method]
        if payload is not None:
            args += ['--input', '-']
        result = command(*args, data=json.dumps(payload).encode() if payload is not None else None)
        return parse(result) if result else None

    def pages(self, path):
        page = 1
        while True:
            items = self.api(f'{path}?per_page=100&page={page}')
            require(isinstance(items, list), 'unexpected GitHub response')
            yield from items
            if len(items) < 100:
                return
            page += 1

    def upload(self, tag, path):
        # Never ask gh to replace assets by name.
        command('gh', 'release', 'upload', tag, path, '--repo', self.repo)


def candidate(config, previous, ref, before=None):
    version = config['version']
    n = number(version)
    tag = 'v' + version
    require(ref in ('refs/heads/main', 'refs/tags/' + tag), 'untrusted ref')
    if n <= FLOOR:
        return None
    require(config.get('channel') in ('stable', 'preview'), 'invalid release channel')
    decode(config['updatePublicKey'], 32)
    if previous == version or before == version:
        return None
    require(newer(version, previous) and (before is None or newer(version, before)), 'not a version bump')
    return tag


def state(gh, tag, commit, tagged):
    # The build number is global across base versions, drafts and both channels.
    require(gh.api('commits/main')['sha'] == commit, 'main has moved')
    tags = {t['name']: t['commit']['sha'] for t in gh.pages('tags')}
    require(not tagged or tag in tags, 'missing event tag')
    require(tags.get(tag, commit) == commit, 'tag SHA mismatch')
    releases = list(gh.pages('releases'))
    for name in set(tags) | {r['tag_name'] for r in releases}:
        if name != tag and VERSION.fullmatch(name.removeprefix('v')):
            require(newer(tag[1:], name.removeprefix('v')), 'build number taken or superseded')
    matches = [r for r in releases if r['tag_name'] == tag]
    require(len(matches) <= 1, 'ambiguous release')
    release = matches[0] if matches else None
    if release is not None:
        require(tag in tags and release['draft'] is True and not release['published_at'],
                'release is public or has no matching tag')
        require(release['target_commitish'] in (commit, 'main'), 'draft target mismatch')
    return tag in tags, release


def assets(gh, rid):
    items = list(gh.pages(f'releases/{rid}/assets'))
    return unique([(a['name'], a) for a in items])


def matches(asset, file):
    path, digest = file
    return (asset['state'] == 'uploaded' and asset['size'] == path.stat().st_size
            and asset.get('digest') == 'sha256:' + digest)


def publish(gh, tag, commit, tagged, preview, body, files):
    exists, draft = state(gh, tag, commit, tagged)
    if not exists:
        gh.api('git/refs', 'POST', {'ref': 'refs/tags/' + tag, 'sha': commit})
    metadata = dict(tag_name=tag, target_commitish=commit, name=tag, body=body, prerelease=preview)
    if draft is None:
        draft = gh.api('releases', 'POST', dict(metadata, draft=True))
    rid = draft['id']
    endpoint = f'releases/{rid}'

    def guard():
        current = gh.api(endpoint)
        require(current['draft'] is True and not current['published_at'] and current['tag_name'] == tag
                and current['target_commitish'] in (commit, 'main'), 'draft changed')

    guard()
    existing = assets(gh, rid)
    require(existing.keys() <= files.keys(), 'unexpected assets in draft')
    for name, file in files.items():
        if name in existing:
            if matches(existing[name], file):
                continue
            guard()
            gh.api('releases/assets/' + str(existing[name]['id']), 'DELETE')
        guard()
        gh.upload(tag, file[0])

    remote = assets(gh, rid)
    require(remote.keys() == files.keys() and all(matches(remote[k], files[k]) for k in files),
            'draft upload verification failed')
    latest = gh.api('releases/latest')['id'] if preview else rid
    _, current = state(gh, tag, commit, True)
    require(current and current['id'] == rid, 'draft replaced')
    guard()
    gh.api(endpoint, 'PATCH', dict(metadata, draft=False, make_latest='false' if preview else 'true'))
    for _ in range(6):
        public = gh.api('releases/tags/' + tag)
        if (public['id'] == rid and public['draft'] is False and public['published_at'] and public['prerelease'] is preview
                and public['tag_name'] == tag and public['body'] == body
                and gh.api('releases/latest')['id'] == latest and (not preview or latest != rid)):
            return
        time.sleep(2)
    raise Blocked('post-publication verification failed; inspect GitHub (no automatic rollback)')


def main(action):
    env = os.environ
    commit, ref = env['GITHUB_SHA'], env['GITHUB_REF']
    require(action in ('prepare', 'publish') and env['GITHUB_EVENT_NAME'] in ('push', 'workflow_dispatch')
            and env['GITHUB_ACTIONS'] == 'true', 'unsupported invocation')
    require(command('git', 'rev-parse', 'HEAD').decode().strip() == commit, 'not main HEAD')
    config = parse(Path(CONFIG).read_bytes())
    require(config['repository'] == env['GITHUB_REPOSITORY'], 'not configured release repository')
    previous = parse(command('git', 'show', 'HEAD^1:' + CONFIG))['version']
    before = None
    if ref == 'refs/heads/main' and env['GITHUB_EVENT_NAME'] == 'push':
        event = parse(Path(env['GITHUB_EVENT_PATH']).read_bytes())
        require(not event['forced'] and re.fullmatch('[a-f0-9]{40}', event['before']), 'unsafe push')
        before = parse(command('git', 'show', event['before'] + ':' + CONFIG))['version']
    tag = candidate(config, previous, ref, before)
    if not tag:
        require(action == 'prepare', 'not a new version')
        print('No new build number; skipping release.')
        return
    body = notes(Path('FORK_CHANGELOG.md').read_text('utf8'), config['version'])
    gh = GitHub(config['repository'])
    tagged = ref.startswith('refs/tags/')
    if action == 'prepare':
        state(gh, tag, commit, tagged)
        with open(env['GITHUB_OUTPUT'], 'a', encoding='utf8') as out:
            print('sha=' + commit, file=out)
    else:
        files = packages(Path('packages'), config, body)
        publish(gh, tag, commit, tagged, config['channel'] == 'preview', body, files)


if __name__ == '__main__':
    try:
        main(sys.argv[1])
    except Blocked as exc:
        sys.exit(str(exc))
    except Exception as exc:
        # Never echo API payloads, command arguments, or the environment.
        sys.exit('Release stopped: ' + type(exc).__name__)
