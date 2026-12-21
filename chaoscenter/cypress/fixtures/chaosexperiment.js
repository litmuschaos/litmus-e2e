// GraphQL operations of the chaos experiments (chaos_experiment.graphqls and chaos_experiment_run.graphqls of
// litmuschaos/litmus)

export const save_experiment = `
    mutation saveChaosExperiment($projectID: ID!, $request: SaveChaosExperimentRequest!) {
        saveChaosExperiment(projectID: $projectID, request: $request)
    }
`

export const list_experiment = `
    query listExperiment($projectID: ID!, $request: ListExperimentRequest!) {
        listExperiment(projectID: $projectID, request: $request) {
            totalNoOfExperiments
            experiments {
                experimentID
                name
                description
                experimentType
                cronSyntax
                isRemoved
                tags
                infra {
                    infraID
                    name
                }
            }
        }
    }
`

export const get_experiment = `
    query getExperiment($projectID: ID!, $experimentID: String!) {
        getExperiment(projectID: $projectID, experimentID: $experimentID) {
            experimentDetails {
                experimentID
                name
                description
                experimentManifest
                infra {
                    infraID
                }
            }
            averageResiliencyScore
        }
    }
`

export const get_experiment_stats = `
    query getExperimentStats($projectID: ID!) {
        getExperimentStats(projectID: $projectID) {
            totalExperiments
        }
    }
`

export const delete_experiment = `
    mutation deleteChaosExperiment($projectID: ID!, $experimentID: String!) {
        deleteChaosExperiment(projectID: $projectID, experimentID: $experimentID)
    }
`

export const run_experiment = `
    mutation runChaosExperiment($projectID: ID!, $experimentID: String!) {
        runChaosExperiment(projectID: $projectID, experimentID: $experimentID) {
            notifyID
        }
    }
`

export const stop_experiment_runs = `
    mutation stopExperimentRuns($projectID: ID!, $experimentID: String!) {
        stopExperimentRuns(projectID: $projectID, experimentID: $experimentID)
    }
`

export const list_experiment_run = `
    query listExperimentRun($projectID: ID!, $request: ListExperimentRunRequest!) {
        listExperimentRun(projectID: $projectID, request: $request) {
            totalNoOfExperimentRuns
            experimentRuns {
                experimentRunID
                experimentID
                phase
            }
        }
    }
`

// A workflow without a chaos fault is accepted by ChaosCenter: only its name has to match the one of the request.
// It is the smallest manifest that a run can complete.
export const workflow_manifest = (name) => JSON.stringify({
    apiVersion: 'argoproj.io/v1alpha1',
    kind: 'Workflow',
    metadata: { name, namespace: 'litmus' },
    spec: {
        entrypoint: 'echo',
        arguments: { parameters: [] },
        templates: [
            {
                name: 'echo',
                container: { image: 'busybox:1.36', command: ['echo'], args: ['chaoscenter e2e'] },
            },
        ],
    },
})
