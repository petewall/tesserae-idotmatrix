# Kubernetes example

This deployment pins the bridge to `cluster-node-3`, tolerates its
`satellite:NoSchedule` taint, and gives the pod access to the host BlueZ
system-bus socket. BlueZ stays running on the Pi host.

Before applying it:

1. Set `TESSERAE_URL` in `deployment.yaml` to your Tesserae server URL.
2. Make sure BlueZ is running on `cluster-node-3` and its adapter is powered
   on. The host must have `/run/dbus/system_bus_socket`.
3. Create the namespace and pairing secret for first registration:

   ```sh
   kubectl apply -f operations/kubernetes/namespace.yaml
   kubectl -n tesserae-idotmatrix create secret generic tesserae-idotmatrix \
     --from-literal=pairing-code='YOUR_TESSERAE_PAIRING_CODE'
   ```

Apply the example with:

```sh
kubectl apply -k operations/kubernetes
```

The token is saved under `/var/lib/tesserae-idotmatrix` on the Pi so it
survives pod replacement. Once pairing succeeds, the secret can be removed;
the deployment marks the secret reference optional and will use the saved
token on later starts.

The image runs as root so it can connect to the host system-bus socket. It is
not privileged and drops Linux capabilities. Review the host D-Bus policy if
BlueZ rejects the connection.
