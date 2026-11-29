import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import manifest from '../manifest'

const root = path.resolve(import.meta.dirname, '..')
const packageJson = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'))

describe('books-quickbooks-import manifest', () => {
    it('declares the required identifiers', () => {
        expect(manifest.name).toBe('QuickBooks Import')
        expect(manifest.slug).toBe('books-quickbooks-import')
        expect(manifest.version).toMatch(/^\d+\.\d+\.\d+$/)
        expect(manifest.description).not.toBe('')
    })

    it('has the version of package.json', () => {
        expect(packageJson.name).toBe('@tinycld/books-quickbooks-import')
        expect(packageJson.version).toBe(manifest.version)
    })

    it('names Books as a dependency by slug', () => {
        expect(manifest.dependencies).toEqual(['books'])
    })

    // Packages never import each other: Books is reached through the
    // PocketBase API. A package dependency on Books would also break an
    // assembly without Books, which is how CI assembles this package.
    it('does not depend on another feature package', () => {
        const deps = {
            ...packageJson.dependencies,
            ...packageJson.peerDependencies,
            ...packageJson.devDependencies,
        }
        const members = Object.keys(deps).filter(name => name.startsWith('@tinycld/'))
        expect(members).toEqual(['@tinycld/package-scripts'])
    })

    // The generator links the module into the CLI shell by these two values;
    // the module path must be the one cli/go.mod declares.
    it('declares the cli module that cli/go.mod names', () => {
        expect(manifest.cli).toEqual({
            package: 'cli',
            module: 'tinycld.org/packages/books-quickbooks-import/cli',
        })
        const goMod = fs.readFileSync(path.join(root, manifest.cli.package, 'go.mod'), 'utf8')
        expect(goMod.split('\n')[0]).toBe(`module ${manifest.cli.module}`)
    })

    // The generator binds the Go module by these two values; the module path
    // must be the one server/go.mod declares.
    it('declares the server module that server/go.mod names', () => {
        expect(manifest.server).toEqual({
            package: 'server',
            module: 'tinycld.org/packages/books-quickbooks-import',
        })
        const goMod = fs.readFileSync(path.join(root, manifest.server.package, 'go.mod'), 'utf8')
        expect(goMod.split('\n')[0]).toBe(`module ${manifest.server.module}`)
    })

    // The generator writes the app's types of the inspect and plan routes
    // from this Go package.
    it('declares the payloads package', () => {
        expect(manifest.payloads).toEqual({ package: 'server/api' })
    })

    it('routes its screens directory', () => {
        expect(manifest.routes).toEqual({ directory: 'screens' })
    })

    // The one way into the import: a link in the Books sidebar, after its
    // navigation, which the link component shows to a Books admin only.
    it('contributes the import link to the Books sidebar', () => {
        const contributions =
            'sidebarContributions' in manifest ? manifest.sidebarContributions : undefined
        expect(contributions).toEqual([
            {
                target: 'books',
                slot: 'sidebar.after-navigation',
                component: 'sidebar-contributions/import-link',
            },
        ])
    })

    // No `nav`: the import has no rail entry. No `sidebar`: core docks a
    // package sidebar only for a manifest that has one, and the screen's
    // widths assume the whole content area.
    it.each([
        'publicRoutes',
        'nav',
        'sidebar',
        'migrations',
        'collections',
    ])('declares no %s', field => {
        expect(field in manifest).toBe(false)
    })
})
