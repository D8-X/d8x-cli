package actions

import (
	"path/filepath"
	"testing"

	"github.com/D8-X/d8x-cli/internal/components"
	"github.com/D8-X/d8x-cli/internal/configs"
	"github.com/D8-X/d8x-cli/internal/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// expecter holds mocked things for expect func
type expecter struct {
	ConfigReadWriter *mocks.MockD8XConfigReadWriter
	Components       *mocks.MockComponentsRunner
}

func TestAWSServerConfigurer(t *testing.T) {
	tests := []struct {
		name    string
		expect  func(*expecter)
		wantErr string
	}{
		{
			name: "enter access token - error",
			expect: func(e *expecter) {
				e.Components.EXPECT().
					NewInput(
						components.TextInputOptPlaceholder("<AWS_ACCESS_KEY>"),
					).Return("", assert.AnError)
			},
			wantErr: assert.AnError.Error(),
		},
		{
			name: "enter access secret - error",
			expect: func(e *expecter) {
				e.Components.EXPECT().
					NewInput(
						components.TextInputOptPlaceholder("<AWS_ACCESS_KEY>"),
					).Return("aws-access-key", nil)
				e.Components.EXPECT().
					NewInput(
						components.TextInputOptPlaceholder("<AWS_SECRET_KEY>"),
						components.TextInputOptMasked(),
					).Return("", assert.AnError)
			},
			wantErr: assert.AnError.Error(),
		},
		{
			name: "enter region - error",
			expect: func(e *expecter) {
				e.Components.EXPECT().
					NewInput(
						components.TextInputOptPlaceholder("<AWS_ACCESS_KEY>"),
					).Return("aws-access-key", nil)
				e.Components.EXPECT().
					NewInput(
						components.TextInputOptPlaceholder("<AWS_SECRET_KEY>"),
						components.TextInputOptMasked(),
					).Return("aws-access-secret", nil)
				e.Components.EXPECT().
					NewInput(
						components.TextInputOptValue("eu-central-1"),
						components.TextInputOptPlaceholder("us-west-1"),
					).Return("", assert.AnError)
			},
			wantErr: assert.AnError.Error(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctl := gomock.NewController(t)
			fakecfgRW := mocks.NewMockD8XConfigReadWriter(ctl)

			ctl1 := gomock.NewController(t)
			fakeTUI := mocks.NewMockComponentsRunner(ctl1)

			expect := &expecter{
				ConfigReadWriter: fakecfgRW,
				Components:       fakeTUI,
			}

			if tt.expect != nil {
				tt.expect(expect)
			}

			c := &Container{
				Input: &InputCollector{
					ConfigRWriter: expect.ConfigReadWriter,
					TUI:           fakeTUI,
				},
			}

			_, err := c.Input.CollectAwProviderDetails(&configs.D8XConfig{})
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestAwsConfigurerGenerateVariables(t *testing.T) {
	a := &awsConfigurer{
		authorizedKey: "the_key",
		D8XAWSConfig: configs.D8XAWSConfig{
			AccesKey:           "the_access_key",
			SecretKey:          "secret",
			Region:             "region",
			LabelPrefix:        "prefix",
			RDSInstanceClass:   "db.t4g.small",
			CreateBrokerServer: true,
			NumWorker:          89,
			DeploySwarm:        true,
		},
	}
	wantVars := []string{
		"-var", "server_label_prefix=prefix",
		"-var", "region=region",
		"-var", "authorized_key=the_key",
		"-var", "db_instance_class=db.t4g.small",
		"-var", "worker_size=t3.small",
		"-var", "create_broker_server=true",
		"-var", "rds_creds_filepath=" + RDS_CREDS_FILE,
		"-var", "create_swarm=true",
		"-var", "num_workers=89",
	}

	assert.Equal(t, wantVars, a.generateVariables())

	wantEnv := []string{
		"AWS_ACCESS_KEY_ID=the_access_key",
		"AWS_SECRET_ACCESS_KEY=secret",
		"AWS_DEFAULT_REGION=region",
	}
	assert.Equal(t, wantEnv, a.awsEnv())
}

func TestRdsCredsPath_IsParentOfTfDir(t *testing.T) {
	tfDir := filepath.Join("tmp", "d8x-cli", "staging", "terraform")
	assert.Equal(t, filepath.Join("tmp", "d8x-cli", "staging", RDS_CREDS_FILE), rdsCredsPath(tfDir))
}
