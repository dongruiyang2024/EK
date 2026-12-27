"""Create or check a standard instance .env without printing secrets."""
import argparse
import os
from pathlib import Path
import re
import secrets
from urllib.parse import urlsplit

parser = argparse.ArgumentParser()
parser.add_argument("action", choices=["init", "check"])
parser.add_argument("directory", type=Path)
parser.add_argument("--bootstrap", action="store_true")
args = parser.parse_args()
env = args.directory / ".env"
keys = {"SYSTEM_AES_KEY": 16, "SYSTEM_SIGNING_KEY": 32, "JWT_SECRET": 32,
        "GRPC_AUTH_TOKEN": 32, "DB_PASSWORD": 24, "REDIS_PASSWORD": 24}
fields = dict.fromkeys(["EK_GATEWAY_URL", "EK_DEPLOYMENT_TOKEN", "EK_CHAT_MODEL",
                        "EK_EMBEDDING_MODEL", "EK_EMBEDDING_DIMENSION", "ADMIN_EMAIL"], "")
fields.update(DISABLE_REGISTRATION="true", FRONTEND_PORT="8088")

if args.action == "init":
    os.umask(0o077)
    args.directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    if env.exists() or (args.directory / "files").exists():
        raise SystemExit("已有配置或资料目录，禁止重新生成密钥")
    with env.open("x", encoding="utf-8") as out:
        for name, value in fields.items():
            print(f"{name}={value}", file=out)
        for name, size in keys.items():
            print(f"{name}={secrets.token_hex(size)}", file=out)
    (args.directory / "files").mkdir()
    print("已生成独立密钥。请填入企业网关、模型及向量维度。")
    raise SystemExit

if env.is_symlink() or env.stat().st_mode & 0o077:
    raise SystemExit(".env 必须为仅部署用户可读写的本地文件")
data = {}
for line in env.read_text(encoding="utf-8").splitlines():
    if not line or line.startswith("#"):
        continue
    name, sep, value = line.partition("=")
    if not sep or name in data or name not in {*fields, *keys}:
        raise SystemExit("配置重复或含未知字段")
    if name in os.environ and os.environ[name] != value:
        raise SystemExit(f"进程环境覆盖了 {name}")
    data[name] = value
for name in [*fields, *keys]:
    if name not in data or (not data[name] and name != "ADMIN_EMAIL"):
        raise SystemExit(f"请填写 {name}")
for name, size in keys.items():
    if not re.fullmatch(r"[0-9a-f]{%d}" % (size * 2), data[name]):
        raise SystemExit(f"{name} 格式不符，请核实原密钥")
if len({data[name] for name in keys}) != len(keys):
    raise SystemExit("不能复用不同用途的密钥")
try:
    url = urlsplit(data["EK_GATEWAY_URL"])
    if url.port == 0:
        raise ValueError
except ValueError:
    raise SystemExit("网关地址或端口无效") from None
if url.scheme != "https" or not url.hostname or not re.fullmatch(r"https://[a-zA-Z0-9.-]+(:[0-9]+)?", data["EK_GATEWAY_URL"]):
    raise SystemExit("网关应填写 HTTPS 源地址，不含路径")
if not re.fullmatch(r"ek_[a-f0-9]{64}", data["EK_DEPLOYMENT_TOKEN"]):
    raise SystemExit("部署凭据格式不符")
for name in ["EK_CHAT_MODEL", "EK_EMBEDDING_MODEL"]:
    if not re.fullmatch(r"[a-zA-Z0-9_.:/-]{1,120}", data[name]):
        raise SystemExit(f"模型名不符合约定，请核对 {name}")
for name, limit in [("EK_EMBEDDING_DIMENSION", 65536), ("FRONTEND_PORT", 65535)]:
    if not data[name].isdigit() or not 1 <= int(data[name]) <= limit:
        raise SystemExit(f"{name} 超出范围")
if args.bootstrap:
    if not re.fullmatch(r"[A-Za-z0-9_.+-]+@[A-Za-z0-9.-]+", data["ADMIN_EMAIL"]):
        raise SystemExit("首次引导需指定管理员邮箱")
    if data["DISABLE_REGISTRATION"] not in {"true", "false"}:
        raise SystemExit("注册开关无效")
elif data["ADMIN_EMAIL"] or data["DISABLE_REGISTRATION"] != "true":
    raise SystemExit("交付前清空引导邮箱并关闭公开注册")
if not (args.directory / "files").is_dir():
    raise SystemExit("资料目录不存在")
print("配置检查通过。仍需核实网关绑定、费率和向量维度。")
