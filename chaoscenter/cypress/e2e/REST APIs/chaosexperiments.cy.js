import { create_env, register_infra, list_infra } from "../../fixtures/chaosinfra";
import {
    save_experiment,
    list_experiment,
    get_experiment,
    get_experiment_stats,
    delete_experiment,
    run_experiment,
    list_experiment_run,
    workflow_manifest,
} from "../../fixtures/chaosexperiment";

// Chaos experiments through the GraphQL API of ChaosCenter.
//
// ChaosCenter only saves and runs an experiment on an infrastructure that is connected (`isActive`), and the
// infrastructure of this installation is not unless its manifest is applied to the cluster. The first group of tests
// does not need that: it covers the listing, the statistics and the errors. The second group saves, updates, runs and
// deletes an experiment and is skipped unless the suite is started with `CYPRESS_connectInfra=true`, in which case the
// manifest of the infrastructure is applied with kubectl (see chaoscenter/README.md).

const ENVIRONMENT_ID = 'exp-e2e';
const INFRA_NAME = 'exp-e2e-infra';
const INFRA_NAMESPACE = 'chaos-e2e';
const MANIFEST_PATH = 'cypress/tmp/exp-e2e-infra.yaml';
const EXPERIMENT_ID = 'exp-e2e-experiment-id';
const EXPERIMENT_NAME = 'exp-e2e-experiment';

describe('testing chaos experiments via REST APIs', () => {

    // the state shared by the tests, they run in order
    const state = {};

    const graphql = (operationName, query, variables) => cy.request({
        method: 'POST',
        url: '/api/query',
        failOnStatusCode: false,
        headers: { Authorization: `Bearer ${localStorage.getItem('accessToken')}` },
        body: { operationName, query, variables },
    });

    const projectID = () => localStorage.getItem('projectID');

    // calls `query` until `done` accepts the response, at most `attempts` times
    const poll = (query, done, attempts, delay) => query().then((response) => {
        if (done(response) || attempts <= 1) {
            return cy.wrap(response);
        }
        cy.wait(delay);
        return poll(query, done, attempts - 1, delay);
    });

    const listInfraRequest = () => graphql('listInfras', list_infra, {
        projectID: projectID(),
        request: { environmentIDs: [ENVIRONMENT_ID] },
    });

    const saveRequest = (description) => graphql('saveChaosExperiment', save_experiment, {
        projectID: projectID(),
        request: {
            id: EXPERIMENT_ID,
            type: 'Experiment',
            name: EXPERIMENT_NAME,
            description,
            manifest: workflow_manifest(EXPERIMENT_NAME),
            infraID: state.infraID,
            tags: ['e2e'],
        },
    });

    beforeEach(() => {
        cy.restoreLocalStorage();
        cy.requestLogin(Cypress.env('username'), Cypress.env('password'));
    });

    afterEach(() => {
        cy.saveLocalStorage();
    });

    it('Create an environment and register an infrastructure to run the experiments on', () => {
        graphql('createEnvironment', create_env, {
            projectID: projectID(),
            request: { environmentID: ENVIRONMENT_ID, name: ENVIRONMENT_ID, description: '', tags: [], type: 'NON_PROD' },
        }).then((response) => {
            expect(response.status).to.equal(200);
            // an environment of a previous run is reused
            if (response.body.errors) {
                expect(response.body.errors[0].message).to.match(/exist/i);
            } else {
                expect(response.body.data.createEnvironment.environmentID).to.equal(ENVIRONMENT_ID);
            }
        });

        graphql('registerInfra', register_infra, {
            projectID: projectID(),
            request: {
                infraScope: 'namespace',
                name: INFRA_NAME,
                environmentID: ENVIRONMENT_ID,
                description: '',
                platformName: 'Kubernetes',
                infraNamespace: INFRA_NAMESPACE,
                infraNsExists: false,
                infraSaExists: false,
                infrastructureType: 'Kubernetes',
                serviceAccount: 'litmus',
                skipSsl: false,
            },
        }).then((response) => {
            expect(response.status).to.equal(200);
            if (response.body.errors) {
                // an infrastructure of a previous run is reused
                expect(response.body.errors[0].message).to.match(/exist/i);
            } else {
                state.manifest = response.body.data.registerInfra.manifest;
            }
        });

        listInfraRequest().then((response) => {
            expect(response.status).to.equal(200);
            const infra = response.body.data.listInfras.infras.find((i) => i.name === INFRA_NAME);
            expect(infra, 'the registered infrastructure').to.not.equal(undefined);
            state.infraID = infra.infraID;
            state.active = infra.isActive;
        });
    });

    describe('without an active infrastructure', () => {

        it('Lists the experiments of the project', () => {
            graphql('listExperiment', list_experiment, {
                projectID: projectID(),
                request: { pagination: { page: 0, limit: 15 } },
            }).then((response) => {
                expect(response.status).to.equal(200);
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                const { totalNoOfExperiments, experiments } = response.body.data.listExperiment;
                expect(totalNoOfExperiments).to.be.a('number');
                expect(experiments).to.be.an('array');
            });
        });

        it('Lists no experiment for a name that does not exist', () => {
            graphql('listExperiment', list_experiment, {
                projectID: projectID(),
                request: { filter: { experimentName: 'no-such-experiment-name' } },
            }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                expect(response.body.data.listExperiment.totalNoOfExperiments).to.equal(0);
                expect(response.body.data.listExperiment.experiments).to.have.length(0);
            });
        });

        it('Gets the statistics of the experiments', () => {
            graphql('getExperimentStats', get_experiment_stats, { projectID: projectID() }).then((response) => {
                expect(response.status).to.equal(200);
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                expect(response.body.data.getExperimentStats.totalExperiments).to.be.a('number');
            });
        });

        it('Negative test case [Get error for getting an experiment which does not exist]', () => {
            graphql('getExperiment', get_experiment, { projectID: projectID(), experimentID: 'no-such-experiment' }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.have.length.greaterThan(0);
                expect(response.body.errors[0].message).to.contain('no matching experiments');
            });
        });

        it('Negative test case [Get error for deleting an experiment which does not exist]', () => {
            graphql('deleteChaosExperiment', delete_experiment, { projectID: projectID(), experimentID: 'no-such-experiment' }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.have.length.greaterThan(0);
            });
        });

        it('Negative test case [Get error for saving an experiment on an infrastructure which is not active]', function () {
            if (state.active) {
                this.skip();
            }
            saveRequest('saved on an inactive infrastructure').then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.have.length.greaterThan(0);
                expect(response.body.errors[0].message).to.contain('inactive infra');
            });
        });

        it('Negative test case [Get error for saving an experiment on an infrastructure which does not exist]', () => {
            graphql('saveChaosExperiment', save_experiment, {
                projectID: projectID(),
                request: {
                    id: 'exp-e2e-unknown-infra',
                    type: 'Experiment',
                    name: 'exp-e2e-unknown-infra',
                    description: '',
                    manifest: workflow_manifest('exp-e2e-unknown-infra'),
                    infraID: 'no-such-infra',
                },
            }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.have.length.greaterThan(0);
                expect(response.body.errors[0].message).to.contain('failed to get infra details');
            });
        });

        it('Negative test case [Get error for saving an experiment without a name]', () => {
            graphql('saveChaosExperiment', save_experiment, {
                projectID: projectID(),
                request: { id: 'exp-e2e-no-name', name: '', description: '', manifest: '{}', infraID: state.infraID },
            }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.have.length.greaterThan(0);
            });
        });
    });

    describe('with an active infrastructure', () => {

        before(function () {
            if (!Cypress.env('connectInfra')) {
                this.skip();
            }
        });

        it('Connect the infrastructure by applying its manifest', function () {
            if (state.active) {
                return;
            }
            expect(state.manifest, 'the manifest returned when the infrastructure was registered').to.be.a('string');
            cy.writeFile(MANIFEST_PATH, state.manifest);
            cy.exec(`kubectl apply -f ${MANIFEST_PATH}`, { timeout: 120000 }).its('code').should('eq', 0);

            // the subscriber pulls its images and connects to ChaosCenter
            poll(listInfraRequest, (response) => {
                const infra = response.body.data.listInfras.infras.find((i) => i.name === INFRA_NAME);
                return infra && infra.isActive;
            }, 40, 10000).then((response) => {
                const infra = response.body.data.listInfras.infras.find((i) => i.name === INFRA_NAME);
                expect(infra.isActive, 'the infrastructure is active').to.equal(true);
                state.active = true;
            });
        });

        it('Save an experiment', () => {
            saveRequest('created by the e2e suite').then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                expect(response.body.data.saveChaosExperiment).to.contain('saved successfully');
            });
        });

        it('List the saved experiment', () => {
            graphql('listExperiment', list_experiment, {
                projectID: projectID(),
                request: { filter: { experimentName: EXPERIMENT_NAME } },
            }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                const { totalNoOfExperiments, experiments } = response.body.data.listExperiment;
                expect(totalNoOfExperiments).to.equal(1);
                expect(experiments[0].experimentID).to.equal(EXPERIMENT_ID);
                expect(experiments[0].name).to.equal(EXPERIMENT_NAME);
                expect(experiments[0].infra.infraID).to.equal(state.infraID);
            });
        });

        it('Get the saved experiment', () => {
            graphql('getExperiment', get_experiment, { projectID: projectID(), experimentID: EXPERIMENT_ID }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                const { experimentDetails } = response.body.data.getExperiment;
                expect(experimentDetails.name).to.equal(EXPERIMENT_NAME);
                expect(experimentDetails.description).to.equal('created by the e2e suite');
                expect(experimentDetails.experimentManifest).to.contain(EXPERIMENT_NAME);
            });
        });

        it('Count the saved experiment in the statistics', () => {
            graphql('getExperimentStats', get_experiment_stats, { projectID: projectID() }).then((response) => {
                expect(response.body.data.getExperimentStats.totalExperiments).to.be.at.least(1);
            });
        });

        it('Update the saved experiment', () => {
            saveRequest('updated by the e2e suite').then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                expect(response.body.data.saveChaosExperiment).to.contain('updated successfully');
            });
            graphql('getExperiment', get_experiment, { projectID: projectID(), experimentID: EXPERIMENT_ID }).then((response) => {
                expect(response.body.data.getExperiment.experimentDetails.description).to.equal('updated by the e2e suite');
            });
        });

        it('Negative test case [Get error for saving a second experiment with the same name]', () => {
            graphql('saveChaosExperiment', save_experiment, {
                projectID: projectID(),
                request: {
                    id: 'exp-e2e-duplicate-id',
                    type: 'Experiment',
                    name: EXPERIMENT_NAME,
                    description: '',
                    manifest: workflow_manifest(EXPERIMENT_NAME),
                    infraID: state.infraID,
                },
            }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.have.length.greaterThan(0);
            });
        });

        it('Run the experiment and list its run', () => {
            graphql('runChaosExperiment', run_experiment, { projectID: projectID(), experimentID: EXPERIMENT_ID }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                expect(response.body.data.runChaosExperiment.notifyID).to.be.a('string').and.not.be.empty;
            });

            const listRuns = () => graphql('listExperimentRun', list_experiment_run, {
                projectID: projectID(),
                request: { experimentIDs: [EXPERIMENT_ID] },
            });
            poll(listRuns, (response) => response.body.data && response.body.data.listExperimentRun.totalNoOfExperimentRuns > 0, 24, 5000).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                const { totalNoOfExperimentRuns, experimentRuns } = response.body.data.listExperimentRun;
                expect(totalNoOfExperimentRuns).to.be.at.least(1);
                expect(experimentRuns[0].experimentID).to.equal(EXPERIMENT_ID);
            });
        });

        it('Delete the experiment', () => {
            graphql('deleteChaosExperiment', delete_experiment, { projectID: projectID(), experimentID: EXPERIMENT_ID }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.equal(undefined);
                expect(response.body.data.deleteChaosExperiment).to.equal(true);
            });
            graphql('getExperiment', get_experiment, { projectID: projectID(), experimentID: EXPERIMENT_ID }).then((response) => {
                expect(response.body.errors, 'GraphQL errors').to.have.length.greaterThan(0);
            });
        });

        after(() => {
            // best effort: take the subscriber of the infrastructure out of the cluster again
            cy.exec(`kubectl delete -f ${MANIFEST_PATH} --ignore-not-found`, { failOnNonZeroExit: false, timeout: 120000 });
        });
    });
});
