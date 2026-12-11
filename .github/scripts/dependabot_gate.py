#!/usr/bin/env python3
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
    if not isinstance(deps, list) or not deps:
        return 'hold', ['no dependency details from fetch-metadata']
    ecosystems = ALLOWED_ECOSYSTEMS - set(ecosystems)
    names = {n.lower() for n in HOLD_NAMES | set(names)}
    reasons = [r for r in (hold_reason(d, ecosystems, names, set(directories)) for d in deps) if r]
    return ('hold' if reasons else 'auto'), reasons


def main(argv):
    if len(argv) != 2:
        print('usage: dependabot_gate.py DEPENDENCIES_JSON', file=sys.stderr)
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
