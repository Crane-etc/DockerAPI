# Pulling an image from docker hub.

```go
DockerAPI.Pull("alpine:latest")
```

By default this will save the image to ```home/imagestore/images/...``` it is recommended that you change the default path to something else:

```go
DockerAPI.StoragePath = "/mystorage"
```
<sub> Saves to ```mystorage/images``` </sub>


::: note
The image will always be in subfolders. 
