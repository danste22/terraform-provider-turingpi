# Write an image to nodes

Writes the same image to nodes 1 and 2. **Everything on their storage is lost.** [How to run it](../README.md).

```bash
terraform apply -var="firmware_url=https://images.example.com/node.img" -var="sha256=..."
```

- The board downloads the image itself, so it must reach the URL.
- Another node, URL or checksum replaces the resource and writes the node again.
- The nodes are off afterwards. See [full-provisioning](../full-provisioning).
