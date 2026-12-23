"""Build the portable price snapshot from public catalog fields only, never local overrides."""
from datetime import datetime, timezone
import json
from pathlib import Path
import re

MODELS = re.compile(
    r"(?:gpt-(?:[456](?:\.\d+)?(?:o)?)(?:-[a-z\d.]+)*|o[134](?:-mini)?|"
    r"claude-(?:sonnet|haiku|opus|fable)-[\w.-]+|gemini-[234][\w.-]+|"
    r"(?:zai/glm|deepseek/deepseek|tencent/hy|moonshotai/kimi|minimax/minimax|xiaomi/mimo|qwen/qwen)[\w.-]*)",
    re.I)
EXCLUDE = re.compile(r"audio|image|vision|tts|realtime|computer-use|healthcare|live|search|transcribe|embedding|research|batch|free")
BASE = Path(__file__).resolve().parents[1] / "rates"


def main():
    BASE.mkdir(exist_ok=True)
    for name in ("litellm", "models-dev", "openrouter"):
        path = Path.home() / ".config/tokscale/cache" / ("pricing-" + name + ".json")
        cache = json.loads(path.read_bytes())
        data = {}
        for model, entry in sorted(cache["data"].items()):
            key = re.sub(r"^(openai|anthropic|google)/", "", model)
            if not MODELS.fullmatch(key) or EXCLUDE.search(model):
                continue
            rates = {key: n for key, n in entry.items()
                     if re.fullmatch(r"(?:input_cost_per_token|output_cost_per_token|cache_(?:creation|read)_input_token_cost)(?:_above_\d+[kh]r?(?:_tokens)?)*", key)
                     and type(n) in (int, float) and n >= 0}
            if rates.get("input_cost_per_token") and rates.get("output_cost_per_token"):
                data[model] = rates
        print(name, len(data), datetime.fromtimestamp(cache["timestamp"], timezone.utc).date())
        if not data:
            raise ValueError("empty catalog")
        (BASE / path.name).write_text(json.dumps(dict(timestamp=cache["timestamp"], data=data),
                                                 indent=2, sort_keys=True) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
