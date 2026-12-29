#!/usr/bin/env python3
"""What a run of the tests did, read from `go test -json`: a test that is skipped in CI is named.

    go test -json ./... > tests.json; rc=$?
    python3 ci/skips.py show tests.json          the packages' results and every failed test's output, as go prints them
    python3 ci/skips.py check ci/skips.txt tests.json
                                                 the count of tests passed, the NAME of every test skipped with its
                                                 reason and where it does run, held against the list; exit 1 when a
                                                 skipped test is not on the list, when a listed one was not skipped,
                                                 when a test failed, when a package or a test began and did not
                                                 end (a run cut short), or when nothing ran
    python3 ci/skips.py check --here ci/skips.txt tests.json
                                                 the same on a maintainer's machine (ci/test.sh outside CI): a listed
                                                 test that ran there and passed is said, not failed (the list is CI's:
                                                 a machine may give what the runner does not, a network namespace)

A run that only prints `ok` for a package says nothing of a test inside it that skipped itself: for want of a
variable nobody sets in CI it would be skipped for ever and nobody would know (nina-car's five tests of the wire with
Theia's supervisor were; claudia, s-6cc9d47a). So every skip is on a list in the repository, each line

    package-path TestName | why it is skipped in CI | where it does run

and a skip that is not on the list fails the run, as does a line of the list whose test ran after all (the list is
then stale: take the line out).
"""
import json
import sys


def read(path):
    """→ (tests: (package, test) → last action, output: (package, test or '') → lines, packages: package → action)."""
    tests, output, packages, loose = {}, {}, {}, []
    begun = {}  # (package, test or '') seen to begin: one with no end is a run cut short (a crash, a time limit)
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            line = line.rstrip("\n")
            try:
                e = json.loads(line)
                if not isinstance(e, dict) or "Action" not in e:
                    raise ValueError
            except ValueError:
                if line.strip():
                    loose.append(line)  # the build's own words, when a package does not compile
                continue
            pkg, test, action = e.get("Package", ""), e.get("Test", ""), e["Action"]
            if action in ("start", "run"):
                begun[(pkg, test)] = True
            if action == "output":
                output.setdefault((pkg, test), []).append(e.get("Output", ""))
            elif action in ("pass", "fail", "skip"):
                if test:
                    tests[(pkg, test)] = action
                else:
                    packages[pkg] = action
    for (pkg, test) in begun:
        if test and (pkg, test) not in tests:
            tests[(pkg, test)] = "cut"
        if not test and pkg not in packages:
            packages[pkg] = "cut"
    return tests, output, packages, loose


def listed(path):
    """→ (package, test) → (why, where). A line that is not `package Test | why | where` is an error."""
    out = {}
    with open(path, encoding="utf-8") as f:
        for n, line in enumerate(f, 1):
            line = line.strip()
            if not line or line.startswith("#"):
                continue
            parts = [p.strip() for p in line.split("|")]
            name = parts[0].split()
            if len(parts) != 3 or len(name) != 2 or not parts[1] or not parts[2]:
                raise SystemExit("%s:%d: not `package TestName | why | where it runs`: %s" % (path, n, line))
            if tuple(name) in out:
                raise SystemExit("%s:%d: %s %s is listed twice" % (path, n, name[0], name[1]))
            out[tuple(name)] = (parts[1], parts[2])
    return out


def show(path):
    tests, output, packages, loose = read(path)
    for line in loose:
        print(line)
    for (pkg, test), action in sorted(tests.items()):
        if action == "fail":
            sys.stdout.write("".join(output.get((pkg, test), [])))
    for pkg, action in sorted(packages.items()):
        if action == "fail":
            sys.stdout.write("".join(output.get((pkg, ""), [])))
        print("%-5s %s" % ({"pass": "ok", "fail": "FAIL", "skip": "?", "cut": "CUT"}[action], pkg))
    return 0


def check(list_path, path, here=False):
    want = listed(list_path)
    tests, _, packages, _ = read(path)
    top = [k for k in tests if "/" not in k[1]]
    passed = sorted(k for k in tests if tests[k] == "pass")
    failed = sorted(k for k in tests if tests[k] == "fail")
    skipped = sorted(k for k in tests if tests[k] == "skip")
    print("PASSED  %d tests (%d with their subtests), in %d packages" %
          (sum(1 for k in top if tests[k] == "pass"), len(passed), sum(1 for a in packages.values() if a == "pass")))
    print("FAILED  %d" % len(failed))
    bare = sorted(p for p in packages if packages[p] == "skip")
    if bare:
        print("WITHOUT A TEST %d packages: %s" % (len(bare), " ".join(bare)))
    print("SKIPPED %d, each by name:" % len(skipped))
    wrong = []
    for k in skipped:
        if k in want:
            print("  %s %s\n      why: %s\n      runs: %s" % (k[0], k[1], want[k][0], want[k][1]))
        else:
            print("  %s %s\n      NOT ON THE LIST (%s)" % (k[0], k[1], list_path))
            wrong.append("%s %s was skipped and is not on the list" % k)
    for k in sorted(want):
        if here and tests.get(k) == "pass":
            print("RAN HERE %s %s (pass): skipped in CI, %s" % (k[0], k[1], want[k][0]))
            continue
        if k not in skipped:
            what = "ran (%s)" % tests[k] if k in tests else "is not a test of this run"
            wrong.append("%s %s is on the list and %s: take its line out" % (k[0], k[1], what))
    if not tests:
        wrong.append("no test ran")
    if failed:
        wrong.append("%d tests failed" % len(failed))
    for pkg in sorted(p for p in packages if packages[p] == "fail"):
        wrong.append("%s failed" % pkg)
    for k in sorted(k for k in tests if tests[k] == "cut"):
        wrong.append("%s %s began and did not end" % k)
    for pkg in sorted(p for p in packages if packages[p] == "cut"):
        wrong.append("%s began and did not end: the run was cut short" % pkg)
    for w in wrong:
        print("FAIL " + w)
    if not wrong:
        print("PASS every skipped test is named on the list, and every line of the list was skipped")
    return 1 if wrong else 0


def main(argv):
    if len(argv) == 2 and argv[0] == "show":
        return show(argv[1])
    if len(argv) == 3 and argv[0] == "check":
        return check(argv[1], argv[2])
    if len(argv) == 4 and argv[0] == "check" and argv[1] == "--here":
        return check(argv[2], argv[3], here=True)
    print(__doc__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
