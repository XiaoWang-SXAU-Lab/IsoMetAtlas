# Project skills

`isometatlas-parameter-tuning/` guides an AI-copilot through:

1. dataset inventory (vendor RAW / mzML);
2. LC-method questions in plain language;
3. ProteoWizard conversion;
4. deterministic OpenMS FeatureFinderMetabo tuning;
5. held-out QC validation and a short recommendation.

## Register the MCP server

The server is local and uses stdio:

```text
python -X utf8 D:/SynologyDrive/SynologyDrive/09-IsoMetAtlas/mcp/server.py
```

In Claude Code:

```bash
claude mcp add isometatlas -- python -X utf8 \
  "D:/SynologyDrive/SynologyDrive/09-IsoMetAtlas/mcp/server.py"
```

## Install the skill

Copy or symlink `isometatlas-parameter-tuning/` into your user skills directory:

```text
C:/Users/<you>/.claude/skills/isometatlas-parameter-tuning/
```

or the project-level `.claude/skills/` directory.

The skill is a guide, not a replacement for the deterministic Python harness.
The LLM must not invent scores or decide pass/fail.
