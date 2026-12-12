#!/usr/bin/env python3
"""Đóng gói APK Crossplay Host không cần Android SDK/aapt2.

Tự mã hoá AndroidManifest.xml nhị phân (AXML) và resources.arsc chứa một icon,
rồi gói cùng classes.dex thành APK chưa ký.

    python3 mkapk.py <classes.dex> <icon.png> <out-unsigned.apk>
"""
import struct
import sys
import zipfile

PACKAGE = "vn.crossplayhost.app"
VERSION_CODE = 2
VERSION_NAME = "2.0"
MIN_SDK = 24
TARGET_SDK = 28
LABEL = "Crossplay Host"
ICON_PATH = "res/mipmap/ic_launcher.png"
ICON_ID = 0x7F010000  # package 0x7f, type 1 (mipmap), entry 0

ANDROID_NS = "http://schemas.android.com/apk/res/android"
ATTR_IDS = {
    "theme": 0x01010000, "label": 0x01010001, "icon": 0x01010002, "name": 0x01010003,
    "exported": 0x01010010, "configChanges": 0x0101001F, "minSdkVersion": 0x0101020C,
    "versionCode": 0x0101021B, "versionName": 0x0101021C, "targetSdkVersion": 0x01010270,
    "windowSoftInputMode": 0x0101022B, "maxSdkVersion": 0x01010271, "usesCleartextTraffic": 0x010104EC,
    "launchMode": 0x0101001D,
}
THEME_NOACTIONBAR = 0x01030129  # @android:style/Theme.DeviceDefault.NoActionBar

T_REF, T_STRING, T_INT_DEC, T_INT_HEX, T_BOOL = 0x01, 0x03, 0x10, 0x11, 0x12


def align4(b):
    return b + b"\0" * ((4 - len(b) % 4) % 4)


def string_pool(strings, utf8=False):
    offsets, data = [], b""
    for s in strings:
        offsets.append(len(data))
        if utf8:
            enc = s.encode("utf-8")
            assert len(s) < 128 and len(enc) < 128
            data += bytes([len(s), len(enc)]) + enc + b"\0"
        else:
            enc = s.encode("utf-16-le")
            data += struct.pack("<H", len(enc) // 2) + enc + b"\0\0"
    data = align4(data)
    header_size = 28
    strings_start = header_size + 4 * len(strings)
    body = b"".join(struct.pack("<I", o) for o in offsets) + data
    flags = 0x100 if utf8 else 0
    return struct.pack("<HHIIIIII", 0x0001, header_size, header_size + len(body),
                       len(strings), 0, flags, strings_start, 0) + body


# ------------------------------------------------------------------ AXML

class El:
    def __init__(self, tag, attrs=None, children=None):
        self.tag, self.attrs, self.children = tag, attrs or [], children or []


def a(name, typ, val, ns=True):
    return (name, typ, val, ns)


def manifest_tree():
    def perm(p):
        return El("uses-permission", [a("name", T_STRING, p)])
    return El("manifest", [
        a("versionCode", T_INT_DEC, VERSION_CODE),
        a("versionName", T_STRING, VERSION_NAME),
        a("package", T_STRING, PACKAGE, ns=False),
    ], [
        El("uses-sdk", [a("minSdkVersion", T_INT_DEC, MIN_SDK), a("targetSdkVersion", T_INT_DEC, TARGET_SDK)]),
        perm("android.permission.INTERNET"),
        perm("android.permission.ACCESS_NETWORK_STATE"),
        perm("android.permission.ACCESS_WIFI_STATE"),
        perm("android.permission.CHANGE_WIFI_MULTICAST_STATE"),
        El("uses-permission", [a("name", T_STRING, "android.permission.WRITE_EXTERNAL_STORAGE"), a("maxSdkVersion", T_INT_DEC, 28)]),
        perm("android.permission.FOREGROUND_SERVICE"),
        perm("android.permission.WAKE_LOCK"),
        perm("android.permission.REQUEST_IGNORE_BATTERY_OPTIMIZATIONS"),
        perm("android.permission.POST_NOTIFICATIONS"),
        El("application", [
            a("theme", T_REF, THEME_NOACTIONBAR),
            a("label", T_STRING, LABEL),
            a("icon", T_REF, ICON_ID),
            a("usesCleartextTraffic", T_BOOL, True),  # bảng điều khiển trên PC là http:// trong mạng LAN
        ], [
            El("activity", [
                a("name", T_STRING, PACKAGE + ".MainActivity"),
                a("exported", T_BOOL, True),
                a("configChanges", T_INT_HEX, 0x0080 | 0x0020 | 0x0400 | 0x0100 | 0x0800),  # orientation|keyboardHidden|screenSize|screenLayout|smallestScreenSize
                a("launchMode", T_INT_DEC, 2),  # singleTask
                a("windowSoftInputMode", T_INT_HEX, 0x20),  # adjustResize
            ], [
                El("intent-filter", [], [
                    El("action", [a("name", T_STRING, "android.intent.action.MAIN")]),
                    El("category", [a("name", T_STRING, "android.intent.category.LAUNCHER")]),
                ]),
            ]),
            # Chạy lõi Crossplay (server) nền, có thông báo thường trực
            El("service", [a("name", T_STRING, PACKAGE + ".HostService"), a("exported", T_BOOL, False)]),
        ]),
    ])


def encode_axml(root):
    # Thu thập chuỗi: tên thuộc tính android (theo đúng thứ tự resource map) đứng đầu.
    attr_names, others = [], []

    def walk(e):
        for (name, typ, val, ns) in e.attrs:
            if ns and name not in attr_names:
                attr_names.append(name)
        for c in e.children:
            walk(c)
    walk(root)

    def add(s):
        if s not in attr_names and s not in others:
            others.append(s)

    def walk2(e):
        add(e.tag)
        for (name, typ, val, ns) in e.attrs:
            if not ns:
                add(name)
            if typ == T_STRING:
                add(val)
        for c in e.children:
            walk2(c)
    add("android")
    add(ANDROID_NS)
    walk2(root)
    strings = attr_names + others
    idx = {s: i for i, s in enumerate(strings)}

    chunks = [string_pool(strings)]
    resmap = b"".join(struct.pack("<I", ATTR_IDS[n]) for n in attr_names)
    chunks.append(struct.pack("<HHI", 0x0180, 8, 8 + len(resmap)) + resmap)
    NONE = 0xFFFFFFFF
    chunks.append(struct.pack("<HHIIIII", 0x0100, 16, 24, 1, NONE, idx["android"], idx[ANDROID_NS]))

    line = [1]

    def emit(e):
        line[0] += 1
        attrs = []
        for (name, typ, val, ns) in e.attrs:
            nsi = idx[ANDROID_NS] if ns else NONE
            if typ == T_STRING:
                raw, data = idx[val], idx[val]
            elif typ == T_BOOL:
                raw, data = NONE, 0xFFFFFFFF if val else 0
            else:
                raw, data = NONE, val
            rid = ATTR_IDS.get(name, 0) if ns else 0
            attrs.append((rid, nsi, idx[name], raw, typ, data))
        # aapt sắp thuộc tính theo resource id
        attrs.sort(key=lambda t: (t[0] == 0, t[0]))
        body = struct.pack("<IIHHHHHH", NONE, idx[e.tag], 20, 20, len(attrs), 0, 0, 0)
        for (_, nsi, ni, raw, typ, data) in attrs:
            body += struct.pack("<IIIHBBI", nsi, ni, raw, 8, 0, typ, data)
        chunks.append(struct.pack("<HHIII", 0x0102, 16, 16 + len(body), line[0], NONE) + body)
        for c in e.children:
            emit(c)
        line[0] += 1
        chunks.append(struct.pack("<HHIIIII", 0x0103, 16, 24, line[0], NONE, NONE, idx[e.tag]))
    emit(root)
    chunks.append(struct.pack("<HHIIIII", 0x0101, 16, 24, line[0] + 1, NONE, idx["android"], idx[ANDROID_NS]))
    body = b"".join(chunks)
    return struct.pack("<HHI", 0x0003, 8, 8 + len(body)) + body


# ------------------------------------------------------------- resources.arsc

def encode_arsc():
    global_pool = string_pool([ICON_PATH], utf8=True)
    type_pool = string_pool(["mipmap"])
    key_pool = string_pool(["ic_launcher"])

    type_spec = struct.pack("<HHIBBHI", 0x0202, 16, 20, 1, 0, 0, 1) + struct.pack("<I", 0)
    config = struct.pack("<I", 64) + b"\0" * 60
    header_size = 8 + 1 + 1 + 2 + 4 + 4 + len(config)
    entries_start = header_size + 4
    entry = struct.pack("<HHI", 8, 0, 0) + struct.pack("<HBBI", 8, 0, T_STRING, 0)
    type_chunk = struct.pack("<HHIBBHII", 0x0201, header_size, entries_start + len(entry),
                             1, 0, 0, 1, entries_start) + config + struct.pack("<I", 0) + entry

    pkg_header_size = 288
    name = PACKAGE.encode("utf-16-le").ljust(256, b"\0")
    type_off = pkg_header_size
    key_off = type_off + len(type_pool)
    pkg_body = type_pool + key_pool + type_spec + type_chunk
    pkg = struct.pack("<HHII", 0x0200, pkg_header_size, pkg_header_size + len(pkg_body), 0x7F) + name + \
        struct.pack("<IIIII", type_off, 1, key_off, 1, 0) + pkg_body
    body = global_pool + pkg
    return struct.pack("<HHII", 0x0002, 12, 12 + len(body), 1) + body


def main():
    dex, icon, out = sys.argv[1:4]
    core = sys.argv[4] if len(sys.argv) > 4 else None
    with zipfile.ZipFile(out, "w") as z:
        def put(name, data, compress=True):
            zi = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))
            zi.compress_type = zipfile.ZIP_DEFLATED if compress else zipfile.ZIP_STORED
            z.writestr(zi, data)
        put("AndroidManifest.xml", encode_axml(manifest_tree()))
        put("resources.arsc", encode_arsc(), compress=False)
        put("classes.dex", open(dex, "rb").read())
        put(ICON_PATH, open(icon, "rb").read(), compress=False)
        if core:
            # Lõi Go (android/arm64). Để trong assets (không phải lib/) để APK vẫn cài được trên máy 32-bit
            # cho chế độ điều khiển từ xa; app chép ra thư mục riêng rồi chạy (targetSdk 28 cho phép).
            put("assets/core/crossplay-core-arm64", open(core, "rb").read())
    print("wrote", out)


if __name__ == "__main__":
    main()
