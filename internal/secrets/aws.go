package secrets

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// Read reads one secret with secretsmanager:GetSecretValue, or one
// parameter with ssm:GetParameter (decrypted), and keeps only its Info.
// Both calls are read-only.
func Read(ctx context.Context, profile string, ref settings.Ref) (Info, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return Info{}, err
	}
	if ref.Region != "" {
		cfg.Region = ref.Region
	}
	switch ref.Store {
	case "Secrets Manager":
		in := &secretsmanager.GetSecretValueInput{SecretId: aws.String(ref.ID)}
		if ref.Stage != "" {
			in.VersionStage = aws.String(ref.Stage)
		}
		if ref.Version != "" {
			in.VersionId = aws.String(ref.Version)
		}
		out, err := secretsmanager.NewFromConfig(cfg).GetSecretValue(ctx, in)
		if err != nil {
			return Info{}, fmt.Errorf("reading %s: %w", ref.ShortName(), err)
		}
		if out.SecretString != nil {
			return Summarize(*out.SecretString), nil
		}
		return Summarize(string(out.SecretBinary)), nil
	case "Parameter Store":
		out, err := ssm.NewFromConfig(cfg).GetParameter(ctx, &ssm.GetParameterInput{
			Name:           aws.String(ref.ID),
			WithDecryption: aws.Bool(true),
		})
		if err != nil {
			return Info{}, fmt.Errorf("reading %s: %w", ref.Name, err)
		}
		return Summarize(aws.ToString(out.Parameter.Value)), nil
	}
	return Info{}, errors.New("cannot read a secret from " + ref.Store)
}
