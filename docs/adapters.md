# Adapters and UI maps

The specification names endpoints and concepts but neither payload shapes nor page structure. Two
kinds of declarative files describe how a target names things. Neither can contain code.

## API adapters

An adapter (`schemas/v1/adapter.schema.json`) maps domain operations to requests and responses. It
can rename, nest and rescale fields and map capabilities without a mandated endpoint, such as
archiving or sharing. It cannot move the endpoints that the specification
mandates in section 16, change expected values or
skip a check.

| Status | Meaning of a payload mismatch |
|---|---|
| `default` | Undetermined: the check is `blocked` or `not_tested`, never failed |
| `verified` | The mapping was checked against the target's documentation: participant failure |
| `synthetic` | Reserved for the built-in target |

`adapters/default.v1.json` contains common conventions. A participant adapter extends it and
overrides only what differs:

```json
{
  "extends": "../default.v1.json",
  "id": "participant-example",
  "version": "1.0.0",
  "status": "verified",
  "justification": "Checked against docs/openapi.yaml at the evaluated commit.",
  "authentication": {
    "mode": "cookie",
    "token_paths": [],
    "csrf": {"cookie": "csrf_token", "header": "X-CSRF-Token"}
  },
  "operations": {
    "archive_universe": {
      "method": "POST",
      "path": "/api/v1/universes/{universe_id}/archive",
      "documentation": "docs/openapi.yaml, operation archiveUniverse"
    }
  }
}
```

Request templates support these directives:

| Directive | Effect |
|---|---|
| `"$name"` | Value from the domain context, for example `$population` or `$rates.growth_bp` |
| `{"$each": "$factions", "as": {...}}` | One rendered element per item |
| `{"$optional": "$name"}` | Omit the field if the value is absent |
| `{"$scale": ["$name", 100]}` | Multiply by an integer, for example to convert units |
| `{"$map": ["$name", "enum"]}` | Translate a value with a table under `enums` |
| `{"$predicate": "$when"}` | Render a condition with the `predicate` templates |

Responses are read with ordered candidate paths under `entities`. The first path that exists wins.

### Rules for writing an adapter

1. Use only the target's documentation and OpenAPI document. Do not read test results first.
2. Every operation cites where the target documents it.
3. Never map around a missing feature. If a capability does not exist, leave it out of the adapter
   and record that in the justification.
4. Store it as `adapters/participants/<slug>.v1.json` and commit it before the evaluation. Reports
   contain its digest and list its documented variations.

## UI maps

`e2e/ui-maps/default.v1.json` lists, for each control, candidate locators in order of preference:
role and accessible name, label, placeholder, text, test id or CSS. Names are case-insensitive
regular expressions. `pages` describes how to reach each page.

With the default map, a control that is not found is `not_tested`. For a participant, copy the file
to `e2e/ui-maps/<slug>.v1.json`, correct the locators from the rendered interface and set `status`
to `verified`. A missing control is then a participant failure. Set an element to `null` if a
reviewer confirmed that it does not exist.
