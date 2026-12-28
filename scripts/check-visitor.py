"""离线验证前端预发布包和触发脚本。无需 GitHub 凭证。"""
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
import textwrap

root = Path(__file__).resolve().parent.parent
with tempfile.TemporaryDirectory() as tmp:
    work = Path(tmp)
    dest = work / 'visitor'
    package = [root / 'scripts/package-visitor.sh', dest]
    subprocess.run(package, check=True)
    files = ['index.html', 'style.css', 'gallery.js']
    assert {p.name for p in dest.iterdir()} == set(files + ['SHA256SUMS'])
    hashes = []
    for name in files:
        content = (dest / name).read_bytes()
        assert content == (root / 'public' / name).read_bytes()
        hashes.append(hashlib.sha256(content).hexdigest() + '  ' + name)
    assert (dest / 'SHA256SUMS').read_text().splitlines() == hashes
    (dest / 'gallery.json').write_text('keep')
    assert subprocess.run(package, capture_output=True).returncode != 0
    assert (dest / 'gallery.json').read_text() == 'keep'

    # 仅模拟固定命令。任何实际网络客户端都不参与。
    for name, body in {
        'git': """case "$1" in
rev-parse) echo "$LOCAL" ;;
branch) echo "$BRANCH" ;;
status) echo "$DIRTY" ;;
*) exit 2 ;;
esac""",
        'gh': """case "$1" in
api) echo "$REMOTE" ;;
workflow) echo "$*" >> "$LOG" ;;
*) exit 2 ;;
esac"""
    }.items():
        path = work / name
        path.write_text('#!/bin/sh\n' + body + '\n')
        path.chmod(0o700)
    log = work / 'calls'
    sha = 'a' * 40
    env = dict(PATH=str(work) + os.pathsep + os.defpath, LOCAL=sha, REMOTE=sha,
               LOG=str(log), BRANCH='main', DIRTY='')
    script = root / 'scripts/publish-visitor.sh'
    subprocess.run([script], env=env, check=True)
    for change in [dict(BRANCH='feature'), dict(DIRTY='changed'), dict(REMOTE='b'*40)]:
        assert subprocess.run([script, '--publish'], env={**env, **change}, capture_output=True).returncode != 0
    assert not log.exists()
    subprocess.run([script, '--publish'], env=env, capture_output=True, check=True)
    assert log.read_text().splitlines() == [
        'workflow run visitor.yml --repo LucienVen/my-gallery --ref main -f commit=' + sha]

    # 只用占位内容和本地 SSH 替身运行通知步骤，验证输入边界与失败传播。
    workflow = (root / '.github/workflows/notify.yml').read_text()
    step = textwrap.dedent(workflow.split('        run: |\n', 1)[1])
    ssh = work / 'ssh'
    ssh.write_text('''#!/bin/bash
set -eu
test -z "${KEY:-}"
test "${!#}" = "$TAG"
[[ "$*" == *StrictHostKeyChecking=yes* ]]
echo "$TAG" >> "$LOG"
exit "$RESULT"
''')
    ssh.chmod(0o700)
    tag = 'visitor-1-1-' + sha
    calls = work / 'notifications'
    summary = work / 'summary'
    env.update(TAG=tag, HOST='example.invalid', PORT='22', HOST_KEY='ssh-ed25519 dummy',
               KEY='dummy', TMPDIR=str(work), LOG=str(calls), RESULT='0',
               GITHUB_STEP_SUMMARY=str(summary))
    for changes in [dict(TAG=tag + ';id'), dict(HOST='-F'), dict(HOST_KEY='invalid')]:
        assert subprocess.run(['bash', '-c', step], env={**env, **changes}).returncode != 0, changes
    assert not calls.exists()
    assert subprocess.run(['bash', '-c', step], env={**env, 'RESULT': '1'}).returncode != 0
    assert not summary.exists()
    subprocess.run(['bash', '-c', step], env=env, check=True)
    assert calls.read_text().splitlines() == [tag, tag] and tag in summary.read_text()
    assert not any(p.is_dir() for p in work.iterdir() if p != dest)
    assert subprocess.run(['sh', root / 'scripts/gallery-notify.sh'],
                          env={'SSH_ORIGINAL_COMMAND': 'id'}).returncode == 64
print('前端文件白名单、摘要、目标目录保护及模拟触发检查通过')
