import { Stack } from 'expo-router'

// With a layout, the package's route is named by its slug, which is the screen
// the app shell's package tabs declare. Without one, each file is its own route
// (`<slug>/<file>`), no declared screen matches a file that is not `index`, and
// a deep link to it does not come back after sign-in.
export default function QuickBooksImportLayout() {
    return <Stack screenOptions={{ headerShown: false }} />
}
