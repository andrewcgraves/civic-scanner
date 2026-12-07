#!/usr/bin/env python3
"""Unit tests for .github/scripts/dependabot_gate.py.

Each case is the `updated-dependencies-json` that dependabot/fetch-metadata
would give for a kind of Dependabot PR, and whether it may merge by itself.

    python3 .github/scripts/test_dependabot_gate.py
"""

import importlib.util
import json
import subprocess
import sys
import unittest
from pathlib import Path

HERE = Path(__file__).parent
spec = importlib.util.spec_from_file_location('dependabot_gate', HERE / 'dependabot_gate.py')
gate = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gate)


def dep(name='github.com/lib/pq', prev='1.10.2', new='1.10.9', kind='patch',
        ecosystem='go_modules', directory='/api', **extra):
    entry = {
        'dependencyName': name, 'dependencyType': 'direct:production',
        'updateType': f'version-update:semver-{kind}' if kind else '',
        'directory': directory, 'packageEcosystem': ecosystem,
        'prevVersion': prev, 'newVersion': new, 'maintainerChanges': False,
    }
    entry.update(extra)
    return entry


class MergesTest(unittest.TestCase):
    def assertAuto(self, deps, **kw):
        verdict, reasons = gate.decide(deps, **kw)
        self.assertEqual((verdict, reasons), ('auto', []))

    def test_a_patch(self):
        self.assertAuto([dep()])

    def test_a_minor_at_1_0_or_above(self):
        self.assertAuto([dep(prev='v1.4.0', new='v1.6.2', kind='minor')])

    def test_a_patch_below_1_0(self):
        self.assertAuto([dep(prev='0.4.1', new='0.4.3')])

    def test_a_group_of_patches_and_minors(self):
        self.assertAuto([dep(), dep(name='vitest', prev='4.1.0', new='4.2.1', kind='minor',
                                    ecosystem='npm_and_yarn', directory='/website')])

    def test_a_held_prefix_only_matches_its_scope(self):
        self.assertAuto([dep(name='@typescript-eslintish/x', prev='1.0.0', new='1.0.1',
                             ecosystem='npm_and_yarn', directory='/website')])


class HoldsTest(unittest.TestCase):
    def assertHold(self, deps, fragment, **kw):
        verdict, reasons = gate.decide(deps, **kw)
        self.assertEqual(verdict, 'hold')
        self.assertTrue(any(fragment in r for r in reasons), reasons)

    def test_a_major(self):
        self.assertHold([dep(prev='4.3.0', new='5.0.0', kind='major')], 'major')

    def test_a_major_that_dependabot_mislabels_as_minor(self):
        self.assertHold([dep(prev='4.3.0', new='5.0.0', kind='minor')], 'major version changes')

    def test_a_group_with_one_major_holds_the_whole_pr(self):
        verdict, reasons = gate.decide([dep(), dep(name='zod', prev='3.25.0', new='4.0.1', kind='major')])
        self.assertEqual(verdict, 'hold')
        self.assertEqual(len(reasons), 1)
        self.assertIn('zod', reasons[0])

    def test_a_minor_below_1_0(self):
        self.assertHold([dep(prev='0.4.1', new='0.5.0', kind='minor')], 'below 1.0')

    def test_anything_below_0_1(self):
        self.assertHold([dep(prev='0.0.3', new='0.0.4')], 'below 0.1')

    def test_an_unclassified_update(self):
        self.assertHold([dep(kind='')], 'unclassified')

    def test_a_prerelease(self):
        self.assertHold([dep(prev='2.1.0', new='2.2.0-rc.1', kind='minor')], 'not a plain release')

    def test_a_go_pseudo_version(self):
        self.assertHold([dep(prev='v0.0.0-20251101000000-abcdef123456',
                             new='v0.0.0-20251201000000-0123456789ab')], 'not a plain release')

    def test_a_downgrade(self):
        self.assertHold([dep(prev='1.10.9', new='1.10.2')], 'goes down')

    def test_github_actions(self):
        self.assertHold([dep(name='actions/setup-node', prev='7.1.0', new='7.2.0', kind='minor',
                             ecosystem='github_actions', directory='/')], 'github_actions')

    def test_docker(self):
        self.assertHold([dep(name='alpine', prev='3.24', new='3.25', kind='minor',
                             ecosystem='docker', directory='/worker')], 'docker')

    def test_the_go_toolchain(self):
        self.assertHold([dep(name='golang', prev='1.26.1', new='1.26.2')], 'hold list')

    def test_typescript_has_no_semver(self):
        self.assertHold([dep(name='typescript', prev='6.0.2', new='6.1.0', kind='minor',
                             ecosystem='npm_and_yarn', directory='/website')], 'hold list')

    def test_other_ecosystems(self):
        for ecosystem in ('pip', 'terraform', 'docker_compose', 'bundler', ''):
            with self.subTest(ecosystem=ecosystem):
                self.assertHold([dep(name='requests', prev='2.31.0', new='2.32.0', kind='minor',
                                     ecosystem=ecosystem, directory='/')], 'always wait')

    def test_a_held_ecosystem(self):
        self.assertHold([dep()], 'go_modules', ecosystems={'go_modules'})

    def test_typescripts_companions(self):
        for name in ('vue-tsc', 'typescript-eslint', '@typescript-eslint/parser'):
            with self.subTest(name=name):
                self.assertHold([dep(name=name, prev='8.1.0', new='8.2.0', kind='minor',
                                     ecosystem='npm_and_yarn', directory='/website')], 'hold list')

    def test_an_extra_held_prefix(self):
        self.assertHold([dep(name='@nuxt/kit', prev='3.1.0', new='3.2.0', kind='minor',
                             ecosystem='npm_and_yarn')], 'hold list', names={'@nuxt/*'})

    def test_new_maintainers(self):
        self.assertHold([dep(maintainerChanges=True)], 'new maintainers')

    def test_a_held_directory(self):
        self.assertHold([dep(name='railway', prev='3.19.1', new='3.20.3', kind='minor',
                             ecosystem='npm_and_yarn', directory='/')], 'updates in /',
                        directories={'/'})

    def test_an_extra_held_name(self):
        self.assertHold([dep(name='next', prev='16.1.0', new='16.2.0', kind='minor',
                             ecosystem='npm_and_yarn')], 'hold list', names={'next'})

    def test_no_details(self):
        self.assertHold([], 'no dependency details')
        self.assertHold(None, 'no dependency details')


class CommandLineTest(unittest.TestCase):
    def run_gate(self, payload, **env):
        return subprocess.run([sys.executable, str(HERE / 'dependabot_gate.py'), payload],
                              capture_output=True, text=True, env={**env, 'PATH': '/usr/bin:/bin'})

    def test_prints_auto(self):
        result = self.run_gate(json.dumps([dep()]))
        self.assertEqual((result.returncode, result.stdout), (0, 'auto\n'))

    def test_prints_hold_and_reasons(self):
        result = self.run_gate(json.dumps([dep(prev='1.0.0', new='2.0.0', kind='major')]))
        self.assertEqual(result.returncode, 0)
        self.assertTrue(result.stdout.startswith('hold\n- github.com/lib/pq 1.0.0 -> 2.0.0'))

    def test_bad_json_holds(self):
        self.assertEqual(self.run_gate('not json').stdout.splitlines()[0], 'hold')

    def test_extra_holds_come_from_the_environment(self):
        payload = json.dumps([dep(name='railway', ecosystem='npm_and_yarn', directory='/')])
        self.assertEqual(self.run_gate(payload, GATE_HOLD_DIRECTORIES='/').stdout.splitlines()[0], 'hold')


if __name__ == '__main__':
    unittest.main()
