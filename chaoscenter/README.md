# ChaosCenter E2E tests

Cypress suites for ChaosCenter: `cypress/e2e/REST APIs` calls the auth and GraphQL APIs directly,
`cypress/e2e/UI` drives the web interface. Specs run in file order and share state (for example the
environment created by the REST specs is reused by the UI specs), so run the whole suite against a fresh
ChaosCenter installation.

```bash
cd chaoscenter
npm ci
CYPRESS_baseUrl=http://<chaoscenter-frontend> npx cypress run
```

ChaosCenter requires a new password at the first login. Before each spec the suite changes the initial password
(`initialPassword`, `litmus`) to `password`, once. Both, and `username`, can be overridden with `CYPRESS_username`,
`CYPRESS_initialPassword` and `CYPRESS_password`. JUnit results are written to `results/`.

## Chaos experiments

`cypress/e2e/REST APIs/chaosexperiments.cy.js` covers the experiments of ChaosCenter through its GraphQL API. ChaosCenter only
saves and runs an experiment on a chaos infrastructure that is connected (`isActive`), which needs the manifest of the
infrastructure to be applied to a cluster, so the spec has two parts:

* Always: listing and filtering the experiments, the experiment statistics, and the errors for unknown experiments and
  infrastructures, for saving on an inactive infrastructure and for a missing name. No cluster access is needed.
* With `CYPRESS_connectInfra=true`: registers an infrastructure in its own namespace (`chaos-e2e`), applies its manifest with
  `kubectl` (the cluster of `KUBECONFIG` has to be the one running ChaosCenter), waits for it to be active (up to about
  7 minutes), then saves, lists, gets, updates, runs and deletes an experiment, and removes the infrastructure again.

```bash
CYPRESS_baseUrl=http://<chaoscenter-frontend> CYPRESS_connectInfra=true npx cypress run --spec "cypress/e2e/REST APIs/chaosexperiments.cy.js"
```

## Asserting on the UI

The UI specs assert on the GraphQL and auth calls made by the page. They used to register handlers for
browser alerts under event names Cypress does not emit (and which referenced an undefined `message`), so
nothing was asserted. Register the call before the action that triggers it:

```js
cy.interceptGraphQL('addChaosHub', 'addChaosHub');
cy.get('button[aria-label = "Connect Hub"]').click();
cy.expectGraphQLSuccess('addChaosHub');      // or cy.expectGraphQLError('addChaosHub', 'name already exists')
```

The workflow `.github/workflows/E2E-chaoscenter-pipeline.yml` installs ChaosCenter with Helm on minikube and
uploads the JUnit results and the screenshots of failed tests as artifacts.
