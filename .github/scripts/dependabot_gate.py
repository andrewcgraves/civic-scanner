#!/usr/bin/env python3
"""Decide whether a Dependabot pull request may merge without a person.

.github/workflows/dependabot-auto-merge.yml runs this on every Dependabot pull
request, with the `updated-dependencies-json` output of
dependabot/fetch-metadata (one entry per dependency the PR changes; a grouped
PR has several). The PR may merge by itself only if EVERY dependency in it
passes EVERY rule below. Any doubt, a version that can't be read, or a field
that is missing means "hold", so a person reviews it.

A dependency is held when:

  1. It is not a Go module or an npm package. Only those two ecosystems may
     merge by themselves; everything else (GitHub Actions, which run with this
     repository's tokens, Docker images, which change the operating system
     under a service, and any ecosystem added later, such as pip or
     Terraform) always waits. Callers can hold Go or npm as well.
  2. It is on the hold list by name: Go and Node toolchains, and TypeScript,
     which ships breaking changes in minor releases, with the packages that
     move in step with it (vue-tsc, typescript-eslint and @typescript-eslint/*).
     A name ending in "*" matches by prefix. Callers can add more.
  3. It lives in a directory the caller holds (for example, infrastructure
     tooling that applies to production).
  4. Dependabot does not call it a semver patch or minor update. That catches
     every major update, and anything Dependabot could not classify.
  5. Either version can't be read as plain MAJOR.MINOR.PATCH (with an
     optional leading "v"), or the new one is a pre-release, a Go
     pseudo-version or a digest. Dependabot's label is not trusted alone:
     the versions are compared here too.
  6. The major version changes, or the version goes down.
  7. The old version is below 1.0.0 and the minor version changes, or it is
     0.0.x and anything changes. Under semver, 0.x minor releases may break
     the API, so they get the same care as a major.
  8. The package's maintainers changed in this release (a supply-chain red
     flag that fetch-metadata reports for npm).

    python3 .github/scripts/dependabot_gate.py DEPENDENCIES_JSON

Prints "auto" or "hold" on the first line, then one "- reason" line per
dependency that was held. Exit 0 either way; exit 2 on bad usage.

Environment (comma-separated, added to the defaults):
  GATE_HOLD_ECOSYSTEMS   e.g. "npm_and_yarn" (removes it from the allowed ones)
  GATE_HOLD_NAMES        e.g. "react,next,@nuxt/*"
  GATE_HOLD_DIRECTORIES  e.g. "/" (Dependabot's directory, as in dependabot.yml)
"""

import json
import os
import re
import sys

ALLOWED_ECOSYSTEMS = {'go_modules', 'npm_and_yarn'}
HOLD_NAMES = {
    'go', 'golang', 'toolchain', 'node', '@types/node',
    'typescript', 'vue-tsc', 'typescript-eslint', '@typescript-eslint/*',
}
ALLOWED_UPDATE_TYPES = {'version-update:semver-patch', 'version-update:semver-minor'}
VERSION = re.compile(r'^v?(\d+)\.(\d+)\.(\d+)$')


def _extra(name):
    return {item.strip() for item in os.environ.get(name, '').split(',') if item.strip()}


def _parse(version):
    match = VERSION.match(version or '')
    return tuple(int(part) for part in match.groups()) if match else None


def _held_name(name, names):
    name = name.lower()
    return any(name.startswith(n[:-1]) if n.endswith('*') else name == n for n in names)


def hold_reason(dep, ecosystems, names, directories):
    """Why this one dependency must wait for a person, or None if it may merge."""
    name = dep.get('dependencyName') or '(unnamed)'
    ecosystem = dep.get('packageEcosystem') or ''
    directory = dep.get('directory') or ''
    prev, new = dep.get('prevVersion') or '', dep.get('newVersion') or ''
    label = f'{name} {prev or "?"} -> {new or "?"}'

    if ecosystem not in ecosystems:
        return f'{label}: {ecosystem or "unknown ecosystem"} updates always wait for review'
    if _held_name(name, names):
        return f'{label}: {name} is on the hold list (toolchain or no semver)'
    if directory in directories:
        return f'{label}: updates in {directory} always wait for review'
    if dep.get('updateType') not in ALLOWED_UPDATE_TYPES:
        kind = dep.get('updateType') or 'unclassified'
        return f'{label}: {kind.replace("version-update:", "")} update'
    old_v, new_v = _parse(prev), _parse(new)
    if old_v is None or new_v is None:
        return f'{label}: not a plain release version, so it cannot be checked'
    if new_v[0] != old_v[0]:
        return f'{label}: major version changes'
    if new_v < old_v:
        return f'{label}: version goes down'
    if old_v[0] == 0 and new_v[1] != old_v[1]:
        return f'{label}: minor update below 1.0, which may break the API'
    if old_v[:2] == (0, 0) and new_v != old_v:
        return f'{label}: any change below 0.1 may break the API'
    if dep.get('maintainerChanges'):
        return f'{label}: the package has new maintainers'
    return None


def decide(deps, ecosystems=frozenset(), names=frozenset(), directories=frozenset()):
    """Return ("auto" or "hold", [reasons])."""
    if not isinstance(deps, list) or not deps:
        return 'hold', ['no dependency details from fetch-metadata']
    ecosystems = ALLOWED_ECOSYSTEMS - set(ecosystems)
    names = {n.lower() for n in HOLD_NAMES | set(names)}
    reasons = [r for r in (hold_reason(d, ecosystems, names, set(directories)) for d in deps) if r]
    return ('hold' if reasons else 'auto'), reasons


def main(argv):
    if len(argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    try:
        deps = json.loads(argv[1])
    except json.JSONDecodeError:
        deps = None
    verdict, reasons = decide(deps, _extra('GATE_HOLD_ECOSYSTEMS'),
                              _extra('GATE_HOLD_NAMES'), _extra('GATE_HOLD_DIRECTORIES'))
    print(verdict)
    for reason in reasons:
        print(f'- {reason}')
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv))
