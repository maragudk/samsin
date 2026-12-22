"""The second builder: makes the next request of a stored conversation, from the file it is stored in.

It shares no code with the builder in Go, and follows the same rules for making a request, so that the two can be
compared byte for byte. It needs nothing outside Python's standard library, and sends nothing.

    python3 rebuild.py <provider> <model> <max output> <stored conversation>
"""

import json
import sys


class Arguments(str):
    """JSON text that goes into the request as it is stored."""


def dump(value):
    if isinstance(value, Arguments):
        return str(value)
    if isinstance(value, dict):
        return "{" + ",".join(dump(k) + ":" + dump(v) for k, v in value.items()) + "}"
    if isinstance(value, list):
        return "[" + ",".join(dump(v) for v in value) + "]"
    return json.dumps(value, ensure_ascii=False)


def schema(**more):
    return {
        "type": "object",
        "properties": {
            "book": {"type": "string", "description": "The title of the book."},
            "page": {"type": "integer", "description": "The page number."},
        },
        "required": ["book", "page"],
        **more,
    }


def turns(pieces):
    """Runs of pieces that go into one message: the person's, the model's, or tool results."""
    current, runs = None, []
    for p in pieces:
        side = "result" if p["kind"] == "toolResult" else p["by"]
        if side != current:
            runs.append((side, []))
            current = side
        runs[-1][1].append(p)
    return runs


def anthropic(c, model, limit):
    messages = []
    for side, run in turns(c["pieces"]):
        content = []
        for p in run:
            text = p.get("clear", "")
            if p["kind"] == "message":
                content.append({"type": "text", "text": text})
            elif p["kind"] == "thought" and p["provider"] == "anthropic":
                content.append({"type": "thinking", "thinking": text, "signature": p["opaque"]})
            elif p["kind"] == "toolCall":
                content.append({"type": "tool_use", "id": p["key"], "name": p["name"], "input": Arguments(text)})
            elif p["kind"] == "toolResult":
                content.append({"type": "tool_result", "tool_use_id": p["call"], "content": text})
        if content:
            messages.append({"role": "assistant" if side == "assistant" else "user", "content": content})
    return {
        "model": model,
        "max_tokens": limit,
        "cache_control": {"type": "ephemeral"},
        "thinking": {"type": "adaptive", "display": "summarized"},
        "output_config": {"effort": "medium"},
        "tools": [{"name": "read_page", "description": c["toolDescription"], "input_schema": schema()}],
        "system": c["system"],
        "messages": messages,
    }


def openai(c, model, limit):
    items = [{"type": "message", "role": "developer", "content": [{"type": "input_text", "text": c["system"]}]}]
    for p in c["pieces"]:
        text = p.get("clear", "")
        if p["kind"] == "message" and p["by"] == "person":
            items.append({"type": "message", "role": "user", "content": [{"type": "input_text", "text": text}]})
        elif p["kind"] == "message":
            phase = {"phase": p["phase"]} if "phase" in p else {}
            items.append({"type": "message", "role": "assistant", "content": [{"type": "output_text", "text": text}], **phase})
        elif p["kind"] == "thought" and p["provider"] == "openai":
            summary = [{"type": "summary_text", "text": text}] if text else []
            items.append({"type": "reasoning", "summary": summary, "encrypted_content": p["opaque"]})
        elif p["kind"] == "toolCall":
            items.append({"type": "function_call", "call_id": p["key"], "name": p["name"], "arguments": text})
        elif p["kind"] == "toolResult":
            items.append({"type": "function_call_output", "call_id": p["call"], "output": text})
    return {
        "model": model,
        "store": False,
        "max_output_tokens": limit,
        "reasoning": {"effort": "medium", "summary": "auto"},
        "tools": [{"type": "function", "name": "read_page", "description": c["toolDescription"], "parameters": schema(additionalProperties=False), "strict": True}],
        "input": items,
    }


def google(c, model, limit):
    names = {p["key"]: p["name"] for p in c["pieces"] if p["kind"] == "toolCall"}
    contents = []
    for side, run in turns(c["pieces"]):
        parts = []
        for p in run:
            text = p.get("clear", "")
            signature = {"thoughtSignature": p["opaque"]} if p.get("provider") == "google" and "opaque" in p else {}
            if p["kind"] == "message":
                parts.append({"text": text, **signature})
            elif p["kind"] == "toolCall":
                parts.append({"functionCall": {"id": p["key"], "name": p["name"], "args": Arguments(text)}, **signature})
            elif p["kind"] == "toolResult":
                parts.append({"functionResponse": {"id": p["call"], "name": names[p["call"]], "response": {"output": text}}})
        if parts:
            contents.append({"role": "model" if side == "assistant" else "user", "parts": parts})
    return {
        "systemInstruction": {"parts": [{"text": c["system"]}]},
        "tools": [{"functionDeclarations": [{"name": "read_page", "description": c["toolDescription"], "parameters": schema()}]}],
        "generationConfig": {"maxOutputTokens": limit, "thinkingConfig": {"thinkingLevel": "medium", "includeThoughts": True}},
        "contents": contents,
    }


def chat(c, model, limit):
    """For Hetzner and for our own servers, which take the same requests."""
    messages = [{"role": "system", "content": c["system"]}]
    for side, run in turns(c["pieces"]):
        if side == "result":
            messages += [{"role": "tool", "tool_call_id": p["call"], "content": p.get("clear", "")} for p in run]
            continue
        if side == "person":
            content = []
            for p in run:
                # The file holds a blob in base64 already.
                if "blob" in p and p["mime"].startswith("audio/"):
                    sound = {"data": p["blob"], "format": p["mime"].removeprefix("audio/")}
                    content.append({"type": "input_audio", "input_audio": sound})
                elif "blob" in p:
                    content.append({"type": "image_url", "image_url": {"url": f"data:{p['mime']};base64,{p['blob']}"}})
                else:
                    content.append({"type": "text", "text": p.get("clear", "")})
            messages.append({"role": "user", "content": content})
            continue
        # A message holds a thought, a text, and calls, each at most once and in that order. Anything else starts another.
        order, last, message = {"thought": 0, "message": 1, "toolCall": 2}, -1, None
        for p in run:
            if p["kind"] == "thought" and p["provider"] not in ("hetzner", "modal"):
                continue
            stage, text = order[p["kind"]], p.get("clear", "")
            if message is None or stage < last or stage == last != 2:
                message = {"role": "assistant"}
                messages.append(message)
            last = stage
            if stage == 0:
                message["reasoning"] = text
            elif stage == 1:
                message["content"] = text
            else:
                function = {"name": p["name"], "arguments": text}
                message.setdefault("tool_calls", []).append({"id": p["key"], "type": "function", "function": function})
    function = {"name": "read_page", "description": c["toolDescription"], "parameters": schema()}
    return {
        "model": model,
        "max_tokens": limit,
        "reasoning_effort": "high",
        "return_token_ids": True,
        "tools": [{"type": "function", "function": function}],
        "messages": messages,
    }


if __name__ == "__main__":
    provider, model, limit, file = sys.argv[1:]
    with open(file, encoding="utf-8") as f:
        stored = json.load(f)
    build = {"anthropic": anthropic, "openai": openai, "google": google, "hetzner": chat, "modal": chat}[provider]
    request = build(stored, model, int(limit))
    sys.stdout.buffer.write(dump(request).encode())
