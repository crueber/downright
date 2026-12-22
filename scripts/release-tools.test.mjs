import test from 'node:test';
import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { createHash, generateKeyPairSync, sign } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const execFileAsync = promisify(execFile);
const ROOT = path.resolve(import.meta.dirname, '..');
const VERIFY_SCRIPT = path.join(ROOT, 'scripts', 'verify-release.sh');
const RELEASE_SCRIPT = path.join(ROOT, 'scripts', 'release.sh');
const WINDOWS_METADATA_SCRIPT = path.join(ROOT, 'scripts', 'windows-metadata.sh');

function runBash(script, args, envOverrides = {}) {
  const env = { ...process.env, ...envOverrides };
  return execFileAsync('bash', [script, ...args], { cwd: ROOT, env })
    .then(({ stdout, stderr }) => ({ code: 0, stdout, stderr }))
    .catch((err) => ({
      code: typeof err.code === 'number' ? err.code : 1,
      stdout: err.stdout || '',
      stderr: err.stderr || '',
    }));
}

function expectedArtifacts(version) {
  const names = [];
  for (const arch of ['arm64', 'amd64']) {
    names.push(
      `Downright-${version}-darwin-${arch}.dmg`,
      `Downright-${version}-darwin-${arch}-app.zip`
    );
  }
  for (const arch of ['amd64', 'arm64']) {
    names.push(
      `Downright-${version}-windows-${arch}-setup.exe`,
      `Downright-${version}-windows-${arch}.zip`
    );
  }
  for (const arch of ['amd64', 'arm64']) {
    names.push(
      `Downright-${version}-linux-${arch}.tar.gz`,
      `Downright-${version}-linux-${arch}-desktop-installer.tar.gz`,
      `Downright-${version}-linux-${arch}.deb`,
      `Downright-${version}-linux-${arch}.rpm`,
      `Downright-${version}-linux-${arch}.pkg.tar.zst`,
      `Downright-${version}-linux-${arch}.AppImage`
    );
  }
  return names;
}

function sha256Hex(buf) {
  return createHash('sha256').update(buf).digest('hex');
}

function createSignedDist(version) {
  const { publicKey, privateKey } = generateKeyPairSync('ed25519');
  const jwk = publicKey.export({ format: 'jwk' });
  const pubHex = Buffer.from(jwk.x, 'base64url').toString('hex');
  const dist = fs.mkdtempSync(path.join(os.tmpdir(), 'dr-verify-release-'));
  const sums = [];
  for (const name of expectedArtifacts(version)) {
    const payload = Buffer.from(`fixture payload for ${name}\n`);
    fs.writeFileSync(path.join(dist, name), payload);
    const digest = createHash('sha256').update(payload).digest();
    const sig = sign(null, digest, privateKey);
    fs.writeFileSync(path.join(dist, `${name}.sig`), `${sig.toString('hex')}\n`);
    sums.push(`${sha256Hex(payload)}  ${name}`);
    sums.push(`${sha256Hex(Buffer.from(`${sig.toString('hex')}\n`))}  ${name}.sig`);
  }
  fs.writeFileSync(path.join(dist, 'SHA256SUMS'), `${sums.join('\n')}\n`);
  return { dist, pubHex };
}

test('verify-release accepts the exact signed artifact matrix', async () => {
  const { dist, pubHex } = createSignedDist('9.9.9');
  try {
    const res = await runBash(VERIFY_SCRIPT, [dist], {
      DOWNRIGHT_VERSION: 'v9.9.9',
      DOWNRIGHT_UPDATE_PUBKEY_HEX: pubHex,
    });
    assert.equal(res.code, 0, res.stderr);
    assert.match(res.stdout, /verified 20 artifacts/);
  } finally {
    fs.rmSync(dist, { recursive: true, force: true });
  }
});

test('verify-release rejects missing artifacts, bad signatures, and incomplete SHA256SUMS', async () => {
  const { dist, pubHex } = createSignedDist('9.9.9');
  try {
    const env = {
      DOWNRIGHT_VERSION: 'v9.9.9',
      DOWNRIGHT_UPDATE_PUBKEY_HEX: pubHex,
    };
    const missingName = expectedArtifacts('9.9.9')[0];
    const original = fs.readFileSync(path.join(dist, missingName));
    fs.rmSync(path.join(dist, missingName));
    const missing = await runBash(VERIFY_SCRIPT, [dist], env);
    assert.notEqual(missing.code, 0);
    assert.match(missing.stderr, /artifact matrix mismatch/i);
    fs.writeFileSync(path.join(dist, missingName), original);

    const sigPath = path.join(dist, `${missingName}.sig`);
    const originalSig = fs.readFileSync(sigPath, 'utf8');
    const badSigText = `${'00'.repeat(64)}\n`;
    fs.writeFileSync(sigPath, badSigText);
    const sumsPath = path.join(dist, 'SHA256SUMS');
    const originalSums = fs.readFileSync(sumsPath, 'utf8');
    const sumsWithBadSig = originalSums.replace(
      new RegExp(`^[0-9a-f]{64}  ${missingName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\.sig$`, 'm'),
      `${sha256Hex(Buffer.from(badSigText))}  ${missingName}.sig`
    );
    fs.writeFileSync(sumsPath, sumsWithBadSig);
    const badSig = await runBash(VERIFY_SCRIPT, [dist], env);
    assert.notEqual(badSig.code, 0);
    assert.match(badSig.stderr, /failed Ed25519 verification/i);
    fs.writeFileSync(sigPath, originalSig);
    fs.writeFileSync(sumsPath, originalSums);

    const filtered = originalSums
      .split('\n')
      .filter((line) => !line.endsWith(` ${missingName}.sig`))
      .join('\n');
    fs.writeFileSync(sumsPath, filtered);
    const badSums = await runBash(VERIFY_SCRIPT, [dist], env);
    assert.notEqual(badSums.code, 0);
    assert.match(badSums.stderr, /SHA256SUMS entries do not match/i);
  } finally {
    fs.rmSync(dist, { recursive: true, force: true });
  }
});

test('release.sh fails closed when update signing keys are missing or malformed', async () => {
  const missingPub = await runBash(RELEASE_SCRIPT, [], {
    DOWNRIGHT_UPDATE_PUBKEY_HEX: '',
    DOWNRIGHT_UPDATE_PRIVKEY_HEX: '11'.repeat(64),
  });
  assert.notEqual(missingPub.code, 0);
  assert.match(missingPub.stderr, /DOWNRIGHT_UPDATE_PUBKEY_HEX is required/);

  const missingPriv = await runBash(RELEASE_SCRIPT, [], {
    DOWNRIGHT_UPDATE_PUBKEY_HEX: '22'.repeat(32),
    DOWNRIGHT_UPDATE_PRIVKEY_HEX: '',
  });
  assert.notEqual(missingPriv.code, 0);
  assert.match(missingPriv.stderr, /DOWNRIGHT_UPDATE_PRIVKEY_HEX is required/);

  const malformed = await runBash(RELEASE_SCRIPT, [], {
    DOWNRIGHT_UPDATE_PUBKEY_HEX: 'zz'.repeat(32),
    DOWNRIGHT_UPDATE_PRIVKEY_HEX: '11'.repeat(64),
  });
  assert.notEqual(malformed.code, 0);
  assert.match(malformed.stderr, /must be hex-encoded/);

  const badLength = await runBash(RELEASE_SCRIPT, [], {
    DOWNRIGHT_UPDATE_PUBKEY_HEX: '22'.repeat(16),
    DOWNRIGHT_UPDATE_PRIVKEY_HEX: '11'.repeat(64),
  });
  assert.notEqual(badLength.code, 0);
  assert.match(badLength.stderr, /invalid length/);
});

test('windows-metadata verifies info.json, manifest, and syso consistency', async () => {
  const info = JSON.parse(
    fs.readFileSync(path.join(ROOT, 'packaging', 'windows', 'info.json'), 'utf8')
  );
  const version = info.info['0409'].ProductVersion;
  assert.ok(version, 'info.json must have info.0409.ProductVersion');
  const ok = await runBash(WINDOWS_METADATA_SCRIPT, ['--verify', version]);
  assert.equal(ok.code, 0, ok.stderr);
  const mismatch = await runBash(WINDOWS_METADATA_SCRIPT, ['--verify', `${version}-mismatch`]);
  assert.notEqual(mismatch.code, 0);
  assert.match(mismatch.stderr, /windows-metadata:/);
});

test('windows-metadata syncs prerelease versions with 4-part numeric fixed/manifest version', async () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'dr-winmeta-pre-'));
  try {
    fs.mkdirSync(path.join(tmp, 'scripts'), { recursive: true });
    fs.mkdirSync(path.join(tmp, 'packaging', 'windows'), { recursive: true });
    fs.mkdirSync(path.join(tmp, 'cmd', 'downright'), { recursive: true });
    fs.copyFileSync(WINDOWS_METADATA_SCRIPT, path.join(tmp, 'scripts', 'windows-metadata.sh'));
    fs.copyFileSync(path.join(ROOT, 'packaging', 'windows', 'info.json'), path.join(tmp, 'packaging', 'windows', 'info.json'));
    fs.copyFileSync(path.join(ROOT, 'packaging', 'windows', 'downright.exe.manifest'), path.join(tmp, 'packaging', 'windows', 'downright.exe.manifest'));

    for (const arch of ['amd64', 'arm64']) {
      const hdr = Buffer.alloc(64);
      hdr.writeUInt16LE(arch === 'amd64' ? 0x8664 : 0xaa64, 0);
      const body = Buffer.concat([
        hdr,
        Buffer.from('.rsrc\0'),
        Buffer.from('0.3.2-rc1', 'utf16le'),
        Buffer.from('version="0.3.2.0"'),
      ]);
      fs.writeFileSync(path.join(tmp, 'cmd', 'downright', `rsrc_windows_${arch}.syso`), body);
    }

    const res = await execFileAsync('bash', [path.join(tmp, 'scripts', 'windows-metadata.sh'), '--sync', 'v0.3.2-rc1'], {
      cwd: tmp,
      env: { ...process.env, PATH: '/usr/bin:/bin' },
    });
    assert.match(res.stdout, /verified for 0\.3\.2-rc1/);

    const syncedInfo = JSON.parse(fs.readFileSync(path.join(tmp, 'packaging', 'windows', 'info.json'), 'utf8'));
    assert.equal(syncedInfo.fixed.file_version, '0.3.2.0');
    assert.equal(syncedInfo.info['0409'].ProductVersion, '0.3.2-rc1');
    const syncedManifest = fs.readFileSync(path.join(tmp, 'packaging', 'windows', 'downright.exe.manifest'), 'utf8');
    assert.match(syncedManifest, /version="0\.3\.2\.0"/);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('build-dmg.sh checks UDIF koly signature at EOF-512 rather than EOF-4', async () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'dr-dmg-koly-'));
  try {
    const fakeBinDir = path.join(tmp, 'bin');
    fs.mkdirSync(fakeBinDir, { recursive: true });
    const appBin = path.join(tmp, 'downright-darwin-arm64');
    fs.writeFileSync(appBin, '#!/bin/sh\necho ok\n', { mode: 0o755 });

    // Create minimal project tree with build-dmg.sh + brand icon + Info.plist.tmpl
    const dmgScriptCopy = path.join(tmp, 'packaging', 'macos', 'build-dmg.sh');
    fs.mkdirSync(path.dirname(dmgScriptCopy), { recursive: true });
    fs.mkdirSync(path.join(tmp, 'assets', 'brand'), { recursive: true });
    fs.copyFileSync(path.join(ROOT, 'packaging', 'macos', 'build-dmg.sh'), dmgScriptCopy);
    fs.copyFileSync(path.join(ROOT, 'packaging', 'macos', 'Info.plist.tmpl'), path.join(tmp, 'packaging', 'macos', 'Info.plist.tmpl'));
    fs.copyFileSync(path.join(ROOT, 'assets', 'brand', 'icon.icns'), path.join(tmp, 'assets', 'brand', 'icon.icns'));
    fs.copyFileSync(path.join(ROOT, 'assets', 'brand', 'icon.svg'), path.join(tmp, 'assets', 'brand', 'icon.svg'));

    // Mock hdiutil/genisoimage/dmg/rcodesign/codesign/zip cleanly
    const writeFakeTool = (name, body) => {
      const p = path.join(fakeBinDir, name);
      fs.writeFileSync(p, `#!/bin/sh\n${body}\n`, { mode: 0o755 });
    };
    writeFakeTool('codesign', 'exit 0');
    writeFakeTool('rcodesign', 'exit 0');
    writeFakeTool('genisoimage', 'out=""; while [ $# -gt 0 ]; do case "$1" in -o) out="$2"; shift 2;; *) shift;; esac; done; printf "iso" > "$out"');

    // Mode 1: koly only in last 4 bytes -> must fail
    const badTailScript = `out=""; for a in "$@"; do out="$a"; done; python3 -c "import sys; sys.stdout.buffer.write(b'DATA' + b'\\x00'*508 + b'koly')" > "$out"`;
    writeFakeTool('hdiutil', badTailScript);
    writeFakeTool('dmg', badTailScript);

    const outDmg = path.join(tmp, 'out.dmg');
    const badRes = await runBash(dmgScriptCopy, [appBin, '0.3.2', outDmg], {
      PATH: `${fakeBinDir}:${process.env.PATH}`,
    });
    assert.notEqual(badRes.code, 0);
    assert.match(badRes.stderr, /missing koly trailer/i);

    // Mode 2: valid 512-byte UDIF trailer starting with koly at EOF-512 and 0000 at EOF-4 -> must pass
    const goodTrailerScript = `out=""; for a in "$@"; do out="$a"; done; python3 -c "import sys; sys.stdout.buffer.write(b'ZLIBDATA' + b'koly' + b'\\x00'*508)" > "$out"`;
    writeFakeTool('hdiutil', goodTrailerScript);
    writeFakeTool('dmg', goodTrailerScript);

    const goodRes = await runBash(dmgScriptCopy, [appBin, '0.3.2', outDmg], {
      PATH: `${fakeBinDir}:${process.env.PATH}`,
    });
    assert.equal(goodRes.code, 0, goodRes.stderr);
    assert.match(goodRes.stdout, /Created /);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

test('install-desktop.sh installs, verifies SHA256SUMS, and uninstalls cleanly while preserving user config', async () => {
  const installerScript = path.join(ROOT, 'scripts', 'install-desktop.sh');
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'dr-install-desktop-'));
  try {
    const fakeHome = path.join(tmp, 'home with space');
    const configDir = path.join(fakeHome, '.config', 'downright');
    fs.mkdirSync(configDir, { recursive: true });
    const configFile = path.join(configDir, 'config.toml');
    fs.writeFileSync(configFile, 'theme = "charcoal"\n');

    const bundleDir = path.join(tmp, 'bundle');
    fs.mkdirSync(path.join(bundleDir, 'icons', 'hicolor', 'scalable', 'apps'), { recursive: true });
    fs.mkdirSync(path.join(bundleDir, 'icons', 'hicolor', '256x256', 'apps'), { recursive: true });
    fs.mkdirSync(path.join(bundleDir, 'icons', 'hicolor', '512x512', 'apps'), { recursive: true });
    fs.writeFileSync(path.join(bundleDir, 'downright'), '#!/bin/sh\necho ok\n', { mode: 0o755 });
    fs.copyFileSync(path.join(ROOT, 'packaging', 'linux', 'downright.desktop'), path.join(bundleDir, 'downright.desktop'));
    fs.copyFileSync(installerScript, path.join(bundleDir, 'install-desktop.sh'));
    fs.copyFileSync(path.join(ROOT, 'LICENSE'), path.join(bundleDir, 'LICENSE'));
    fs.copyFileSync(path.join(ROOT, 'assets', 'brand', 'icon.svg'), path.join(bundleDir, 'icons', 'hicolor', 'scalable', 'apps', 'downright.svg'));
    fs.copyFileSync(path.join(ROOT, 'assets', 'brand', 'icon-256.png'), path.join(bundleDir, 'icons', 'hicolor', '256x256', 'apps', 'downright.png'));
    fs.copyFileSync(path.join(ROOT, 'assets', 'brand', 'icon-512.png'), path.join(bundleDir, 'icons', 'hicolor', '512x512', 'apps', 'downright.png'));

    const archiveName = 'Downright-9.9.9-linux-amd64-desktop-installer.tar.gz';
    const archivePath = path.join(tmp, archiveName);
    await execFileAsync('tar', ['-czf', archivePath, '-C', bundleDir, '.']);

    const goodDigest = sha256Hex(fs.readFileSync(archivePath));
    const goodSums = path.join(tmp, 'SHA256SUMS');
    fs.writeFileSync(goodSums, `${goodDigest}  ${archiveName}\n`);

    const badSums = path.join(tmp, 'SHA256SUMS.bad');
    fs.writeFileSync(badSums, `${'0'.repeat(64)}  ${archiveName}\n`);

    const env = {
      ...process.env,
      HOME: fakeHome,
      XDG_DATA_HOME: path.join(fakeHome, '.local', 'share'),
      XDG_CONFIG_HOME: path.join(fakeHome, '.config'),
    };
    const runSh = (args) =>
      execFileAsync('sh', [installerScript, ...args], { cwd: ROOT, env })
        .then(({ stdout, stderr }) => ({ code: 0, stdout, stderr }))
        .catch((err) => ({ code: typeof err.code === 'number' ? err.code : 1, stdout: err.stdout || '', stderr: err.stderr || '' }));

    const badRes = await runSh(['--from-archive', archivePath, '--checksums', badSums]);
    assert.notEqual(badRes.code, 0);
    assert.match(badRes.stderr, /SHA-256 verification failed/i);

    const installRes = await runSh(['--from-archive', archivePath, '--checksums', goodSums]);
    assert.equal(installRes.code, 0, installRes.stderr);

    const binPath = path.join(fakeHome, '.local', 'bin', 'downright');
    const desktopPath = path.join(fakeHome, '.local', 'share', 'applications', 'downright.desktop');
    const svgPath = path.join(fakeHome, '.local', 'share', 'icons', 'hicolor', 'scalable', 'apps', 'downright.svg');
    const png256Path = path.join(fakeHome, '.local', 'share', 'icons', 'hicolor', '256x256', 'apps', 'downright.png');
    const png512Path = path.join(fakeHome, '.local', 'share', 'icons', 'hicolor', '512x512', 'apps', 'downright.png');

    assert.equal(fs.statSync(binPath).mode & 0o111, 0o111, 'installed binary must be executable');
    const desktop = fs.readFileSync(desktopPath, 'utf8');
    assert.match(desktop, new RegExp(`^Exec="${binPath.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}" %F$`, 'm'));
    assert.match(desktop, /^Keywords=.*markdown;/m);
    assert.match(desktop, /^StartupWMClass=downright$/m);
    assert.ok(fs.existsSync(svgPath));
    assert.ok(fs.existsSync(png256Path));
    assert.ok(fs.existsSync(png512Path));

    const uninstallRes = await runSh(['--uninstall']);
    assert.equal(uninstallRes.code, 0, uninstallRes.stderr);
    assert.ok(!fs.existsSync(binPath));
    assert.ok(!fs.existsSync(desktopPath));
    assert.ok(!fs.existsSync(svgPath));
    assert.ok(!fs.existsSync(png256Path));
    assert.ok(!fs.existsSync(png512Path));
    assert.equal(fs.readFileSync(configFile, 'utf8'), 'theme = "charcoal"\n');
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});
