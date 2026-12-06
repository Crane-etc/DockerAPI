You can extract a Docker image's filesystem using the `ExtractImage` function.

```go
dockerapi.ExtractImage(ImageDir, PathToExtractTo)
```

  `ImageDir`: Directory that contains the downloaded image and its layers.

  `PathToExtractTo`: Output directory for the extracted filesystem.

