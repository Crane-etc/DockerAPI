You can download an image's manifest list using the `GetmanifestList` function.

```go
dockerapi.GetmanifestList(URL, Token)
```

  `URL`: Manifest list URL.

  `Token`: Registry authentication token.

You can find a compatible manifest for your system using the `FindCompatible` function.

```go
dockerapi.FindCompatible(Data)
```

  `Data`: Manifest list JSON.

You can download a specific image manifest using the `GetManifest` function.

```go
dockerapi.GetManifest(Digest, Token, Repository)
```

  `Digest`: Manifest digest.

  `Token`: Registry authentication token.

  `Repository`: Image repository.

You can download an image blob using the `DownloadBlob` function.

```go
dockerapi.DownloadBlob(Repository, Digest, Token)
```

  `Repository`: Image repository.

  `Digest`: Blob digest.

  `Token`: Registry authentication token.

