"""Offline: python3 -B scripts/release_test.py (OpenSSL 3, no GitHub or Go)."""
import base64
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import release as r

OLD = '1.0.0-0.0.18'
V = '1.0.0-0.0.19'
TAG = 'v' + V
MAIN = 'refs/heads/main'
BODY = '- 修复播放问题\n- 优化设置'
CONFIG = dict(version=V, repository='test/music', channel='stable',
              updatePublicKey=base64.b64encode(bytes(32)).decode())


class Gates(unittest.TestCase):
    # Neither a workflow-only change nor a channel edit should reissue a version.
    def test_skip(self):
        self.assertIsNone(r.candidate({'version': OLD}, OLD, MAIN))
        self.assertIsNone(r.candidate(CONFIG, V, MAIN))
        self.assertIsNone(r.candidate(CONFIG, OLD, MAIN, V))
        self.assertEqual(r.candidate(CONFIG, OLD, MAIN), TAG)
        self.assertEqual(r.candidate(dict(CONFIG, channel='preview'), OLD, 'refs/tags/' + TAG), TAG)

    # Reject ambiguous versions, bad channels and untrusted refs.
    def test_invalid(self):
        for v in ['1.0.0', 'v' + V, V + '\n', '01.0.0-0.0.19', '1.0.0-0.0.019', V + 'a', 19]:
            self.assertRaises(r.Blocked, r.candidate, dict(CONFIG, version=v), OLD, MAIN)
        for channel in [None, True, 'Stable', 'beta', 'preview ']:
            self.assertRaises(r.Blocked, r.candidate, dict(CONFIG, channel=channel), OLD, MAIN)
        for ref in ['refs/heads/dev', 'refs/tags/v' + OLD]:
            self.assertRaises(r.Blocked, r.candidate, CONFIG, OLD, ref)
        self.assertRaises(r.Blocked, r.candidate, CONFIG, '0.1.2-0.0.20', MAIN)

    # No base-version fallback, duplicate headings, long or non-Chinese bullets.
    def test_notes(self):
        header = f'## [{V}] - 2026-12-16\n'
        section = header + BODY
        other = '## [1.0.0]\n- 不应出现在本次发布\n'
        self.assertEqual(r.notes((other + section + '\n' + other).replace('\n', '\r\n'), V), BODY)
        self.assertEqual(r.notes(header + '- ' + '中' * 60, V), '- ' + '中' * 60)
        for s in [other, section + '\n' + section, header, header + '- abc', header + '说明',
                  header + '- ' + '中' * 61, header + '- 中文\n' * 6]:
            self.assertRaises(r.Blocked, r.notes, s, V)


class Packages(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(dir='.')
        self.addCleanup(tmp.cleanup)
        root = self.root = Path(tmp.name)
        key = root / 'test.key'
        r.command('openssl', 'genpkey', '-algorithm', 'Ed25519', '-out', key)
        pub = r.command('openssl', 'pkey', '-in', key, '-pubout', '-outform', 'DER')[-32:]
        self.config = dict(CONFIG, updatePublicKey=base64.b64encode(pub).decode())
        source = root / r.SOURCE
        source.write_bytes(b'source')
        check = patch.object(r, 'SOURCE_SHA', r.sha(source))
        check.start()
        self.addCleanup(check.stop)
        for system, label in [('windows', 'Windows'), ('darwin', 'macOS')]:
            folder = root / ('packages-' + label)
            sums = {}
            for arch in ['amd64', 'arm64']:
                target = system + '-' + arch
                directory = folder / target
                directory.mkdir(parents=True)
                if system == 'windows':
                    names = [f'mygo-music-xeu-setup-{V}-{arch}.exe', 'install.ps1']
                else:
                    names = [f'mygo-music-xeu-{V}-{arch}.dmg', 'install.sh']
                for name in names:
                    p = directory / name
                    p.write_bytes(name.encode())
                    sums[name] = r.sha(p)

                def signed(name):
                    p = directory / name
                    p.write_bytes(name.encode())
                    sums[name] = r.sha(p)
                    msg = root / 'digest'
                    msg.write_bytes(bytes.fromhex(sums[name]))
                    sig = r.command('openssl', 'pkeyutl', '-sign', '-rawin', '-inkey', key, '-in', msg)
                    return dict(url=f'https://github.com/test/music/releases/download/{TAG}/{name}',
                                size=len(name), signature=base64.b64encode(sig).decode())

                m = signed(f'mygo-music-xeu-{V}-{target}.tar.gz')
                delta = signed(f'mygo-music-xeu-{OLD}-to-{V}-{target}.delta')
                delta['from'] = OLD
                m.update(version=V, notes=BODY, deltas=[delta])
                self.manifest = directory / f'update-{target}.json'
                self.manifest.write_text(json.dumps(m))
            (folder / 'SHA256SUMS').write_text(''.join(f'{v}  {k}\n' for k, v in sums.items()))

    # Verify all four actual archives and deltas, then corrupt one manifest at a time.
    def test_signed(self):
        files = r.packages(self.root, self.config, BODY)
        self.assertEqual(len(files), 20)
        self.assertEqual(len(r.checksums(self.root / 'SHA256SUMS')), 14)
        m = json.loads(self.manifest.read_text())
        for key, value in [('notes', BODY + ' '), ('version', OLD), ('url', m['url'].replace(V, OLD)),
                           ('size', 0), ('signature', m['deltas'][0]['signature'])]:
            self.manifest.write_text(json.dumps(dict(m, **{key: value})))
            with self.assertRaises((r.Blocked, subprocess.CalledProcessError)):
                r.packages(self.root, self.config, BODY)

    # Empty, stale and mixed files must block publication, even with correct manifests.
    def test_damage(self):
        for pattern, data in [('*.exe', b'bad'), ('install.ps1', b''), ('*.dmg', b''),
                              ('install.sh', b''), ('SHA256SUMS', b'bad'), (r.SOURCE, b'bad')]:
            path = next(self.root.rglob(pattern))
            original = path.read_bytes()
            path.write_bytes(data)
            self.assertRaises(r.Blocked, r.packages, self.root, self.config, BODY)
            path.write_bytes(original)


class Fake(r.GitHub):
    def __init__(self):
        self.tags, self.items, self.writes = [], [], []
        self.release = None
        self.latest = 1
        self.interrupt = self.race = self.wrong_latest = False

    def api(self, path, method='GET', payload=None):
        path = path.split('?')[0]
        if method != 'GET':
            self.writes.append((path, payload))
        if path == 'commits/main':
            return {'sha': 'head'}
        if path == 'tags':
            return self.tags
        if path == 'git/refs':
            self.tags.append(dict(name=TAG, commit=dict(sha=payload['sha'])))
        elif path == 'releases' and method == 'POST':
            self.release = dict(payload, id=2, published_at=None)
            return self.release
        elif path == 'releases':
            return [self.release] if self.release else []
        elif path == 'releases/2/assets':
            return self.items
        elif path == 'releases/assets/3' and method == 'DELETE':
            self.items.clear()
        elif path == 'releases/latest':
            return dict(id=self.latest)
        elif path == 'releases/tags/' + TAG:
            return self.release
        elif path == 'releases/2':
            if method == 'PATCH':
                self.release.update(payload, published_at='today')
                if payload['make_latest'] == 'true' and not self.wrong_latest:
                    self.latest = 2
            return self.release
        else:
            raise AssertionError(path)

    def upload(self, tag, path):
        self.writes.append(('upload', path.name))
        if self.interrupt:
            self.interrupt = False
            self.items.append(dict(name=path.name, id=3, state='starter'))
            raise OSError()
        self.items.append(dict(name=path.name, id=3, state='uploaded', size=path.stat().st_size,
                               digest='sha256:' + r.sha(path)))
        if self.race:
            self.tags.append(dict(name='v1.1.0-0.0.20', commit=dict(sha='other')))


class Publication(unittest.TestCase):
    def setUp(self):
        self.gh = Fake()
        path = Path(__file__)
        self.files = {path.name: (path, r.sha(path))}

    def publish(self, preview=False):
        r.publish(self.gh, TAG, 'head', False, preview, BODY, self.files)

    # A failed upload can resume, but neither channel may be edited after publication.
    def test_resume(self):
        for preview in [True, False]:
            self.gh = g = Fake()
            g.interrupt = True
            self.assertRaises(OSError, self.publish, preview)
            self.assertTrue(g.release['draft'])
            self.publish(preview)
            self.assertFalse(g.release['draft'])
            self.assertEqual(g.release['body'], BODY)
            self.assertEqual(g.release['prerelease'], preview)
            self.assertEqual(g.release['make_latest'], str(not preview).lower())
            self.assertEqual(g.latest, 1 if preview else 2)
            writes = g.writes.copy()
            self.assertRaises(r.Blocked, self.publish, preview)
            self.assertEqual(writes, g.writes)

    # A bad server digest leaves a draft and a later retry repairs only that asset.
    def test_remote_digest(self):
        with patch('release.sha', return_value='0' * 64):
            self.assertRaises(r.Blocked, self.publish)
        self.assertTrue(self.gh.release['draft'])
        self.publish()
        self.assertFalse(self.gh.release['draft'])
        self.assertEqual(len(self.gh.items), 1)

    # A public body different from the verified notes is a failed release check.
    @patch('release.time.sleep')
    def test_wrong_body(self, _):
        api = self.gh.api

        def changed(path, *args):
            result = api(path, *args)
            if path == 'releases/tags/' + TAG:
                return dict(result, body=BODY + '\n')
            return result

        with patch.object(self.gh, 'api', changed):
            self.assertRaises(r.Blocked, self.publish)
        self.assertFalse(self.gh.release['draft'])

    # Recheck global build numbers immediately before going public.
    def test_race(self):
        self.gh.race = True
        self.assertRaises(r.Blocked, self.publish)
        self.assertTrue(self.gh.release['draft'])

    # Missing or moved tags, stale main and cross-base collisions cannot write.
    def test_refs(self):
        self.assertRaises(r.Blocked, r.state, self.gh, TAG, 'head', True)
        self.assertRaises(r.Blocked, r.state, self.gh, TAG, 'old', False)
        for name in [TAG, 'v1.1.0-0.0.19']:
            self.gh.tags = [dict(name=name, commit=dict(sha='other'))]
            self.assertRaises(r.Blocked, self.publish)
            self.assertFalse(self.gh.writes)

    # A post-check failure must not patch the public release again.
    @patch('release.time.sleep')
    def test_latest(self, _):
        self.gh.wrong_latest = True
        self.assertRaises(r.Blocked, self.publish)
        self.assertFalse(self.gh.release['draft'])
        self.assertEqual(sum(path == 'releases/2' for path, _ in self.gh.writes), 1)


if __name__ == '__main__':
    unittest.main()
