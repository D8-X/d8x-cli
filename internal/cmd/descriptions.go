package cmd

// MainDescription is the description text for d8x cli tool
const MainDescription = `CLI for provisioning, deploying, and managing D8X trader backend infrastructure.

Run d8x setup --help for available setup subcommands.
`

const SetupDescription = `Command setup performs D8X cluster setup.

Run "d8x setup" with no subcommand to drive the full guided flow (it prints a STEP X/N banner before each piece). Pick a subcommand below to run one piece on its own.

Infrastructure configs are stored in the backend-nginx-infra-config GitHub repo.
Secrets are loaded from Bitwarden or .env file.
`

const ProvisionDescription = `Command provision performs resource provisioning with terraform.

Currently supported providers are:
	- linode
	- aws	

Provisioning Linode resources requires you to provide linode token, database id and region
information. Database provisioning is not included by default, since it takes up
to half an hour to complete. Therefore, you will need to provision database manually, before 
running the provision command.

Provisioning AWS resources will require you to provide your AWS access and
secret keys. We recommend creating a dedicated IAM user with sufficient
permissions to manage your VPCs, EC2 instances, RDS instances. When using AWS 
provider, RDS Postgres instance is provisioned automatically.
`

const SwarmDeployDescription = `Command swarm-deploy performs docker swarm cluster deployment

This command establishes ssh access to your manager node, copies required
configurations files to the server and deploys the docker stack which consists 
of d8x trader backend services (main, history, candles).

Subsequent runs will reupload modified configuration files and redeploy the
stack. Old running stack will be removed, therefore you should make sure to
backup any data if needed.
`

const SwarmNginxDescription = `Command swarm-nginx performs nginx + certbot setup for d8x trader backend docker swarm deployment on manager node.`

const ConfigureDescription = `Command configure performs configuration of provisioned resources with ansible.`

const RotateDescription = `Command rotate replaces a secret on every server of the selected environment
and stores the new value in Bitwarden. Use it when someone loses access to the
team, together with revoking their Linode, GitHub and Bitwarden access.

Only Linode deployments are supported. An unlocked Bitwarden vault (BW_SESSION)
is required, since the new value is stored there.`

const RotateSSHKeyDescription = `Command ssh-key replaces the SSH key of the environment (Bitwarden field
SSH_KEY_{ENV}) on the manager, every worker and the broker.

Steps, in this order:
  1. connect to every server with the current key and check sudo
  2. generate a new ed25519 key and add it to authorized_keys of the ssh user
  3. check that the new key works on every server
  4. save the new key to Bitwarden
  5. remove the old key from the ssh user and root; keys the cli does not
     manage are listed and removed only if you confirm
  6. check that every server refuses the old key

The old key keeps working until the new one is verified and saved, so a
failure never locks the cli out. If a step fails, rerun the command: it resumes
with the same new key.

The command refuses to run unless every linode_instance in
terraform/linode/main.tf of the infra repo has
  lifecycle { ignore_changes = [authorized_keys] }
since Linode recreates a server whose authorized_keys change.`

const RotatePasswordDescription = `Command password sets a new sudo password for the ssh user on the manager,
every worker and the broker, and saves it to Bitwarden as SERVER_PASSWORD_{ENV}.

Every server is checked before any is changed. Logins use the SSH key, so a
failure cannot lock the cli out; rerun the command to finish with the same new
password.`
