# Examples

| Directory | What it does |
|-----------|--------------|
| [basic](./basic) | Switches two nodes on |
| [flash-firmware](./flash-firmware) | Writes an image to two nodes. Everything on their storage is lost. |
| [full-provisioning](./full-provisioning) | Writes an image, sets the power of all nodes and reads the console |
| [board-settings](./board-settings) | Name, time servers, fan and health of the board |

`provider`, `resources` and `data-sources` hold the examples of the
[documentation](../docs/index.md), one for each object.

```bash
export TURINGPI_USERNAME=root
export TURINGPI_PASSWORD=...
export TURINGPI_ENDPOINT=https://turingpi.local # optional

cd examples/basic
terraform init
terraform apply
```

`terraform destroy` switches off the nodes that `turingpi_power` manages.
