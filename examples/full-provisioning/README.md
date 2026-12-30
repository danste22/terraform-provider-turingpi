# Full provisioning example

Writes an image to node 1 if there is one, switches nodes 1, 2 and 4 on and node 3 off, and then shows what node 1
wrote to its console. [How to run it](../README.md).

```bash
terraform apply
terraform apply -var="firmware_url=https://images.example.com/node.img" # everything on node 1 is lost
```

Terraform does not wait for the operating system of a node. `turingpi_uart` shows what is there when it reads, and
reading takes the text off the board. Wait for SSH or the API of the cluster in the module that needs it.
