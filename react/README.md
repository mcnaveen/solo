# @mcnaveen/solo

The React and Vite part of [Solo](https://github.com/mcnaveen/solo), a web framework for Go and React. Your app ships as one program.

> **Beta.** The API can change in every version. Use the same version as the Go module `github.com/mcnaveen/solo`.

You do not install this package by hand. The command `solo new` adds it to a new app:

```sh
go install github.com/mcnaveen/solo/cmd/solo@latest
solo new my-app
```

It gives `Link`, `useForm`, `useLive`, `useShared`, `usePage`, `navigate`, `refresh` and `ClientOnly`, and the Vite plugin `@mcnaveen/solo/vite`. See the [guide](https://github.com/mcnaveen/solo#guide).
