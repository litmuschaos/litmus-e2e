# Contributing to Litmus E2E

Welcome to Litmus!! This guide goes over in detail the contribution process for litmus-e2e.

Litmus is an Apache 2.0 Licensed project and uses the standard GitHub pull requests process to review and accept contributions. We welcome improvements from all contributors, new and experienced.

Litmus E2E contributors:

* Improve existing e2e tests
* Add new tests to increase stability
* Maintain the e2e framework and the GitHub Actions pipelines
* Keep e2e builds healthy
* Maintain the [E2E website and nightly dashboard](https://litmuschaos.github.io/litmus-e2e) with the coverage

Contributions are not limited to the above mentioned items. In case you have ideas for improving the E2E, please create an issue or a PR.

## How the repository is organised

litmus-e2e tests the Litmus chaos components and experiments. The tests run in [GitHub Actions](.github/workflows) pipelines (`.gitlab-ci.yml` and `templates/` are the legacy GitLab configuration).

| Path | Content |
|------|---------|
| `tests/` | Ginkgo suites for pod-level and node-level experiments, experiment tunables, install and cleanup |
| `components/` | Ginkgo suites for the operator, engine, experiment and result checks |
| `platform/` | Ginkgo suites for AWS, Azure, GCP, VMware and OS experiments (these need cloud credentials) |
| `pkg/` | Shared helpers used by the suites (clients, install, validation, reporting, environment variables) |
| `Cypress/` | ChaosCenter (Litmus portal) frontend E2E tests, see [Cypress/Readme.md](Cypress/Readme.md) |
| `litmus/` | Scripts and values used to install ChaosCenter and litmusctl in the pipelines |
| `Makefile` | One target per suite (`make pod-delete`), these are what the pipelines call |
| `.github/workflows/` | The pipelines. Every pipeline has a nightly twin (`nightly-*`) that runs on a schedule |
| `dashboard/`, `scripts/report/`, `dashboard-test/` | The nightly dashboard, its report generator and its tests, see [docs/nightly.md](docs/nightly.md) |
| `.master-plan.yml` | The list of planned test cases, see [master-plan.md](master-plan.md) |

More details on running the experiment suites are in [docs/bdd-tests.md](docs/bdd-tests.md).

## Steps to Contribute

* Find an issue to work on or create a new one. Issues for this repository are tracked at [litmuschaos/litmus-e2e](https://github.com/litmuschaos/litmus-e2e/issues). A good starting point is the [good first issues](https://github.com/litmuschaos/litmus-e2e/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) and the checklist in the modernization tracker [#412](https://github.com/litmuschaos/litmus-e2e/issues/412), where each item is sized for a single PR.
* You can also pick a test to add from [.master-plan.yml](.master-plan.yml) with label `test/status: "Not Done"`, or propose a new test in `.master-plan.yml`.
* Claim your issue by commenting your intent to work on it to avoid duplication of efforts.
* [Fork](https://docs.github.com/en/get-started/quickstart/fork-a-repo) the repository on GitHub and clone your fork. Keep the original repository as the `upstream` remote:

  ```bash
  git clone https://github.com/<your-user>/litmus-e2e.git && cd litmus-e2e
  git remote add upstream https://github.com/litmuschaos/litmus-e2e.git
  ```

* Create a branch from the latest `master` for your work, one branch per change:

  ```bash
  git fetch upstream
  git switch -c <your-branch> upstream/master
  ```

* Make your changes and test them locally (see below).
* Commit your changes with a [sign-off](#sign-your-work). The commit message should convey the need for, and notes about, the change.
* Push your branch to your fork (`git push -u origin <your-branch>`) and submit a pull request to the `master` branch of litmuschaos/litmus-e2e. Fill in the [pull request template](.github/PULL_REQUEST_TEMPLATE.md) and link the issue.
* Keep each pull request to one reviewable change. Large work, such as a dependency or framework migration, is easier to review as a series of PRs.

A sample PR flow is outlined [here](https://guides.github.com/introduction/flow/). A more detailed one is [here](https://gist.github.com/Chaser324/ce0505fbed06b947d962).

### Test your changes locally

The checks that do not need a Kubernetes cluster:

```bash
go build ./...
go vet ./...
go test ./pkg/ -count=1
```

The experiment suites need a cluster with `KUBECONFIG` set. Install Litmus and the application first, then run the suite you changed (every `make` target is listed in the [Makefile](Makefile)):

```bash
make build-litmus app-deploy
make pod-delete
make app-cleanup litmus-cleanup
```

For the ChaosCenter tests, follow [Cypress/Readme.md](Cypress/Readme.md). The nightly dashboard tests are described in [dashboard-test/README.md](dashboard-test/README.md).

### Run the pipelines on your fork

The pipelines are triggered manually with `workflow_dispatch` and check out the repository and branch given in their `e2eTestRepo` and `e2eTestBranch` inputs. Both default to `litmuschaos/litmus-e2e` and `master`. To run a pipeline against your change, enable GitHub Actions on your fork, start the workflow from the *Actions* tab of the fork and set `e2eTestRepo` to `<your-user>/litmus-e2e` and `e2eTestBranch` to your branch. Add a link to the run, or a terminal snippet, to your pull request.

### Add a test in the E2E pipeline

If you're writing a _new test_ and it is ready to be added to the pipeline, follow these steps:

* Add the suite as `tests/<test-name>_test.go` (or under `components/` or `platform/`). Read configuration through `environment.GetENV` in [pkg/environment](pkg/environment/environment.go), so that it can be set with environment variables.
* Add a target to the [Makefile](Makefile) that runs it, following the existing targets:

  ```make
  .PHONY: <test-name>
  <test-name>:

  	@echo "Running <test-name> experiment"
  	@go test tests/<test-name>_test.go -v -count=1
  ```

* Add a step that calls `make <test-name>` to the matching job in the pipeline, for example [pod-level-pipeline.yml](.github/workflows/pod-level-pipeline.yml), and to its nightly twin (`nightly-pod-level-pipeline.yml`). Name the step with the test case id, such as `TCID-K3S-GENERIC-APP-<TEST-NAME>`.
* If the test uses a new environment variable, set it in the `env` of the job in the workflow (and as an input of the workflow if it should be configurable).
* Add or update the test case in [.master-plan.yml](.master-plan.yml) (the `tcid` format is explained in [master-plan.md](master-plan.md)) and in the experiment status table of [docs/bdd-tests.md](docs/bdd-tests.md).
* Cloud and VM experiments (`platform/`) run in their own pipelines (`aws-`, `azure-`, `gcp-`, `vmware-` and `m-agent-experiment-pipeline`) and need credentials that are stored as repository secrets. Ask a maintainer in the issue if your test needs a new secret.

### Sign your work

We use the Developer Certificate of Origin (DCO) as an additional safeguard for the LitmusChaos project. This is a well established and widely used mechanism to assure that contributors have confirmed their right to license their contribution under the project's license. Please add a line to every git commit message:

```
  Signed-off-by: Random J Developer <random@developer.example.org>
```

The email id should match the email id provided in your GitHub profile.

If you set your `user.name` and `user.email` in git config, you can sign your commit automatically with `git commit -s`.

You can also use git [aliases](https://git-scm.com/book/en/v2/Git-Basics-Git-Aliases) like `git config --global alias.ci 'commit -s'`. Now you can commit with `git ci` and the commit will be signed.

If you forgot to sign, `git commit --amend -s` fixes the last commit, and `git rebase --signoff upstream/master` signs every commit of your branch.

## Community

We organize Litmus into Special Interest Groups or SIGs in order to improve our workflow and to easily manage this community project. The developers within each SIG have autonomy and ownership over that SIG's part of Litmus.

Like everything else in Litmus, a SIG is an open, community effort. We thrive on a lively and friendly open-source community. Anybody is welcome to jump into a SIG and begin writing or fixing tests, critiquing design proposals and reviewing code.

SIG-Testing is [here](https://github.com/litmuschaos/litmus/wiki/Special-Interest-Groups#sig-testing)! You can also reach the community on the [Slack channel](https://kubernetes.slack.com/archives/CNXNB0ZTN) or through [GitHub issues](https://github.com/litmuschaos/litmus-e2e/issues).
