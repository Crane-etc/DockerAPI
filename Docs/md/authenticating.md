# Authenticating with the Docker Hub.

The DockerHub uses a token to authenticate with the API. This token can be retrieved by using the ``GetToken`` function. This function will return a token that can be used to authenticate with DockerHub.

```go
token, err := dockerapi.GetToken("library/alpine")
if err != nil {
    fmt.Println(err)
}
```

::: note
some functions like Pull itself doesnt require a token as it requests it itelf.