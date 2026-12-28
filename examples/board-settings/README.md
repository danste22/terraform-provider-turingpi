# Board settings

Hostname, NTP, and cooling against bmcd hive 2.59.0.

```bash
export TURINGPI_USERNAME=root
export TURINGPI_PASSWORD=turing
terraform init
terraform apply
```

<!-- BEGIN_TF_DOCS -->


## Usage

## Requirements

| Name | Version |
| ---- | ------- |
| <a name="requirement_turingpi"></a> [turingpi](#requirement\_turingpi) | ~> 2.0.0 |

## Providers

| Name | Version |
| ---- | ------- |
| <a name="provider_turingpi"></a> [turingpi](#provider\_turingpi) | ~> 2.0.0 |

## Modules

No modules.

## Resources

| Name | Type |
| ---- | ---- |
| [turingpi_cooling.fan](https://registry.terraform.io/providers/freed-dev-llc/turingpi/latest/docs/resources/cooling) | resource |
| [turingpi_hostname.board](https://registry.terraform.io/providers/freed-dev-llc/turingpi/latest/docs/resources/hostname) | resource |
| [turingpi_ntp.board](https://registry.terraform.io/providers/freed-dev-llc/turingpi/latest/docs/resources/ntp) | resource |
| [turingpi_health.board](https://registry.terraform.io/providers/freed-dev-llc/turingpi/latest/docs/data-sources/health) | data source |

## Inputs

No inputs.

## Outputs

| Name | Description |
| ---- | ----------- |
| <a name="output_health"></a> [health](#output\_health) | Board health document from the BMC. |

## Inputs

No inputs.

## Outputs

| Name | Description |
| ---- | ----------- |
| <a name="output_health"></a> [health](#output\_health) | Board health document from the BMC. |

## Providers

| Name | Version |
| ---- | ------- |
| <a name="provider_turingpi"></a> [turingpi](#provider\_turingpi) | ~> 2.0.0 |

## Requirements

| Name | Version |
| ---- | ------- |
| <a name="requirement_turingpi"></a> [turingpi](#requirement\_turingpi) | ~> 2.0.0 |
<!-- END_TF_DOCS -->
