"""离线验证前端预发布包和触发脚本。无需 GitHub 凭证。"""
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile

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
print('前端文件白名单、摘要、目标目录保护及模拟触发检查通过')
