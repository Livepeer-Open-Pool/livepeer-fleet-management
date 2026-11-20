"""A customer of the live-transcode runner, as its gateway is: it reserves a
session on the node, starts the runner, feeds a live source on the session's
Trickle channel, reads the renditions and the events back, drains, and
releases the session. Adapted from the runner's own stack test
(livepeer-mux-concept, runners/live-transcode/tests/stack).

It runs from the runner's image, which holds the SDK and ffmpeg, and prints
one line of JSON saying what it saw; fleet/contracttest/realrunner_test.go
reads it. Usage: customer.py <app id> [seconds of source].
"""

import asyncio
import contextlib
import json
import os
import subprocess
import sys
import time
from pathlib import Path

import aiohttp
from livepeer_gateway.trickle_publisher import TricklePublisher
from livepeer_gateway.trickle_subscriber import TrickleSubscriber

# The node as it names itself to customers, and, where that name does not
# lead to it from here, where it is: the node answers only under the first,
# and gives it in every URL. The local stack's node names itself by a port
# on the host's loopback; an install's, by a name that leads to it.
NODE = os.environ["NODE"]
NODE_FROM_HERE = os.environ.get("NODE_FROM_HERE", "")
SEGMENT_S = 2.0


async def carry(port: int, host: str, to: int) -> None:
    """Listen on this container's loopback at the node's own port, and carry each connection to the node."""

    async def pipe(reader: asyncio.StreamReader, writer: asyncio.StreamWriter) -> None:
        with contextlib.suppress(Exception):
            while data := await reader.read(65536):
                writer.write(data)
                await writer.drain()
        with contextlib.suppress(Exception):
            writer.close()

    async def accept(reader: asyncio.StreamReader, writer: asyncio.StreamWriter) -> None:
        try:
            node_reader, node_writer = await asyncio.open_connection(host, to)
        except OSError:
            writer.close()
            return
        await asyncio.gather(pipe(reader, node_writer), pipe(node_reader, writer))

    await asyncio.start_server(accept, "127.0.0.1", port)


def source(directory: Path, seconds: int) -> list[bytes]:
    """A 1080p test picture with a tone, as MPEG-TS in two-second pieces."""
    directory.mkdir(parents=True)
    picture = f"testsrc2=size=1920x1080:rate=30:duration={seconds}"
    args = ["ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", picture]
    args += ["-f", "lavfi", "-i", f"sine=duration={seconds}", "-c:v", "libx264", "-preset", "veryfast"]
    args += ["-g", "60", "-pix_fmt", "yuv420p", "-c:a", "aac", "-f", "segment", "-segment_time", "2"]
    subprocess.run([*args, "-segment_format", "mpegts", str(directory / "%03d.ts")], check=True)
    return [piece.read_bytes() for piece in sorted(directory.glob("*.ts"))]


async def read(url: str, into: list[tuple[float, bytes]], until_drained: bool = False) -> None:
    subscriber = TrickleSubscriber(url, start_seq=0)
    try:
        while (segment := await subscriber.next()) is not None:
            reader = segment.make_reader()
            chunks = []
            while (chunk := await reader.read()) is not None:
                chunks.append(chunk)
            await segment.close()
            data = b"".join(chunks)
            into.append((time.monotonic(), data))
            if until_drained and b'"type":"drained"' in data:
                return
    finally:
        await subscriber.close()


def streams(segment: bytes) -> list[dict[str, object]]:
    path = Path("/tmp/segment.ts")
    path.write_bytes(segment)
    probed = subprocess.run(
        ["ffprobe", "-v", "error", "-print_format", "json", "-show_streams", str(path)],
        capture_output=True,
        check=True,
    )
    return sorted(
        ({"codec": s["codec_name"], "height": s.get("height", 0)} for s in json.loads(probed.stdout)["streams"]),
        key=lambda s: str(s["codec"]),
    )


async def session(app: str, seconds: int) -> dict[str, object]:
    if NODE_FROM_HERE:
        host, port = NODE_FROM_HERE.rsplit(":", 1)
        await carry(int(NODE.rsplit(":", 1)[1]), host, int(port))
    pieces = source(Path("/tmp/source"), seconds)
    seen: dict[str, object] = {"source_segments": len(pieces)}
    events: list[tuple[float, bytes]] = []
    renditions: dict[str, list[tuple[float, bytes]]] = {}
    fed: list[float] = []
    async with aiohttp.ClientSession() as http:
        async with http.post(f"{NODE}/apps/{app}/session") as answer:
            reserved = await answer.json()
        seen["session_id"] = reserved["session_id"]
        app_url, control_url = reserved["app_url"].rstrip("/"), reserved["control_url"].rstrip("/")
        try:
            start = {"schema_version": 1, "broadcast_id": "brd_fleet", "epoch": 1, "profile": "h264-hls-1080-live"}
            async with http.post(f"{app_url}/v1/live/start", json=start) as answer:
                seen["start_status"] = answer.status
                body = await answer.text()
            if seen["start_status"] != 201:
                seen["start_body"] = body[:2000]
                return seen
            started = json.loads(body)
            channels = started["channels"]
            seen["encoder"] = started.get("encoder", {}).get("name", "")
            renditions = {name: [] for name in channels["renditions"]}
            readers = [asyncio.create_task(read(channels["events"], events, until_drained=True))]
            readers += [asyncio.create_task(read(url, renditions[name])) for name, url in channels["renditions"].items()]
            publisher = TricklePublisher(channels["source"], "video/mp2t")
            began = time.monotonic()
            for index, piece in enumerate(pieces):  # live: a piece every two seconds
                await asyncio.sleep(max(0.0, began + index * SEGMENT_S - time.monotonic()))
                fed.append(time.monotonic())
                async with await publisher.next() as segment:
                    await segment.write(piece)
            await publisher.close()  # the source ends, then the drain is asked for
            async with http.post(f"{app_url}/v1/live/stop", json={"drain": True}) as answer:
                seen["stop_status"] = answer.status
            with contextlib.suppress(asyncio.TimeoutError):
                await asyncio.wait_for(readers[0], 60)
            for reader in readers[1:]:
                reader.cancel()
                with contextlib.suppress(asyncio.CancelledError):
                    await reader
        finally:
            async with http.post(f"{control_url}/stop") as answer:
                seen["release_status"] = answer.status
    lines = [json.loads(line) for _, data in events for line in data.decode().splitlines()]
    seen["events"] = [line["type"] for line in lines]
    seen["ladder"] = [r["name"] for line in lines if line["type"] == "ladder" for r in line["renditions"]]
    seen["rendition_segments"] = {name: len(got) for name, got in renditions.items()}
    top = renditions.get("1080p", [])
    if len(top) > 1:
        seen["streams_1080p"] = streams(top[1][1])
    # How long after a piece was fed its 1080p segment was on its channel, once the encoder is under way.
    lags = [top[n][0] - fed[n] for n in range(2, min(len(fed), len(top)))]
    seen["max_lag_ms"] = round(max(lags) * 1000) if lags else -1
    return seen


if __name__ == "__main__":
    app_id = sys.argv[1]
    length = int(sys.argv[2]) if len(sys.argv) > 2 else 16
    print(json.dumps(asyncio.run(session(app_id, length))))
