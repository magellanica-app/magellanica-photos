# Deployment

The application runs on the NAS as containers: the application, its [media service](#media-service), PostgreSQL and the nightly backup. [First start](#first-start) builds the application from the source. [Running from an image](#running-from-an-image), which the README's quick start does, needs no source. Commands for an installation that exists are written for the latter: run them in the folder with your `docker-compose.yml`. From the source, run them at the repository root and add `-f deploy/compose.yaml` after `docker compose`.

## First start

```sh
cp deploy/.env.example deploy/.env
chmod 600 deploy/.env
```

Edit `deploy/.env`:

| Variable | Default | Purpose |
|---|---|---|
| `POSTGRES_PASSWORD` | required | Password of the database superuser, which the backups use. Use only URL-safe characters |
| `APP_DB_PASSWORD` | required | Password of the role the application uses, another one than above. Use only URL-safe characters. See [Database role](#database-role) |
| `TLS_DIR` | `./data/tls` | Folder for the HTTPS certificate the application makes, with its private key. Keep it |
| `TLS_CERT_FILE`, `TLS_KEY_FILE` | empty | [A certificate of your own](#a-certificate-of-your-own), as paths in the container |
| `POSTGRES_DIR` | `./data/postgres` | Database files. Use an SSD if the NAS has one |
| `CACHE_DIR` | `./data/cache` | Previews. Use an SSD if the NAS has one |
| `LIBRARY_DIR` | `./data/library` | Original photos |
| `IMPORT_DIR` | `./data/import` | Folder scanned for imports, mounted read-only |
| `FOLDERS_DIR` | `./data/folders` | Folders read where they are. See [Library folders](#library-folders) |
| `FOLDERS_MODE` | `ro` | `rw` lets the application delete files there. See [Deleting files](#deleting-files) |
| `IMPORT_STABLE_SECONDS` | `60` | How long a file must stay unchanged before a folder scan imports it |
| `WORKERS` | `3` | Photos processed at once. Keep at least one core free for the UI |
| `MEDIA_TOKEN` | required | At least 16 characters that the media service proves it knows. See [Media service](#media-service) |
| `MEDIA_REPLICAS` | `4` | Files the media service reads at once; one more than `WORKERS` |
| `MEDIA_SOCKET` | `/run/media/socket` | Leave it out. Set to nothing, the application reads the files itself. See [Small machines](#small-machines) |
| `MEDIA_MEMORY_LIMIT` | `1536M` | Memory each replica of the media service may take. See [RAW photos](#raw-photos) |
| `POSTGRES_SHARED_BUFFERS` | `1GB` | Memory PostgreSQL holds for itself, such as `256MB` where memory is short |
| `MEMORY_LIMIT` | `1G` | Memory the application container may take |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. See [Logs](#logs) |
| `LOG_FORMAT` | `text` | `text`, or `json` for a log collector |
| `BACKUP_DIR` | `./data/backups` | Nightly database dumps. See [Backups](#backups) |
| `BACKUP_TIME` | `03:00` | When the nightly dump runs, as `HH:MM` |
| `BACKUP_KEEP` | `14` | How many nightly dumps are kept |
| `TZ` | `UTC` | Time zone of `BACKUP_TIME`, for example `Europe/Moscow` |
| `ML_URL` | empty | The ML service, for example `http://mac.local:8090`. See [Search and people](#search-and-people) |
| `ML_TOKEN` | empty | Token the application sends to the ML service. People need it, and so does a service on another machine: `make ml` without it listens to its own machine only |
| `MAX_MEGAPIXELS` | `250` | The largest picture that is decoded, from 1 to 1000. A larger one is kept and marked as failed. Lower it where memory is short |
| `DISK_RESERVE` | empty | The least free space kept on every volume, such as `5G`, whatever is set in the application. See [Disk space](#disk-space) |
| `RESUMABLE_UPLOADS` | on | `false` turns off [uploads in pieces](#uploads-in-pieces) |
| `CLIENT_IP_HEADER` | empty | Header in which a trusted proxy gives the client's address. See [Wrong passwords](#wrong-passwords) |
| `HTTPS_PORT` | `443` | HTTPS port on the host |

Relative paths are relative to the `deploy` folder.

The application runs as UID 1000, and Docker creates missing folders as root, so create them first and hand them over:

```sh
mkdir -p /path/to/library /path/to/cache /path/to/import /path/to/folders /path/to/tls
sudo chown 1000:1000 /path/to/library /path/to/cache /path/to/tls
sudo chmod -R a+rX /path/to/import /path/to/folders
```

The application only reads the import and library folders, so UID 1000 needs no more than read access there, unless you turn on [deleting files](#deleting-files).

Then start everything and create the first administrator. Other users are managed in the web interface.

```sh
docker compose -f deploy/compose.yaml up -d --build
docker compose -f deploy/compose.yaml exec app magellanica-photos create-admin admin
```

The last command waits for a password. Type it and press Enter. The password is visible while you type.

Open `https://<address of the NAS>/`. The application makes a self-signed certificate on its first start, so browsers warn once. [HTTPS from the application](#https-from-the-application) tells how to use a certificate of your own.

## HTTPS from the application

The application can serve HTTPS itself, next to HTTP, so no proxy is needed. The Compose files and the TrueNAS YAML turn it on; elsewhere it is off until `HTTPS_ADDR` is set.

| Variable | Meaning |
|---|---|
| `HTTPS_ADDR` | Where to serve HTTPS, such as `:8443`; publish the port of the container too |
| `TLS_CERT_FILE`, `TLS_KEY_FILE` | A certificate and its key in PEM, set together |
| `TLS_DIR` | Without the two above: a folder in which the application makes a self-signed certificate once and keeps it. Mount a volume there, outside the library, that the application's user can write into |

Keep `TLS_DIR` as you keep the data: a new certificate has a new fingerprint, and every phone that trusted the old one asks again. Changed certificate files are loaded without a restart. `CLIENT_IP_HEADER` is ignored on this listener, which clients reach directly.

To pair a phone, open the web interface over this address. The QR code then carries the certificate's fingerprint, for apps that read it. Behind a proxy it carries none; point a proxy at the HTTP listener (`HTTP_ADDR`), not at this one, or the code would name a certificate the phone never sees. Browsers warn about a self-signed certificate.

### A certificate of your own

A certificate that your devices trust removes the browsers' warning: one from your NAS, one for a domain of yours, or one from a local CA such as [mkcert](https://github.com/FiloSottile/mkcert). Put the certificate and its key, both in PEM and readable by UID 1000 (568 on TrueNAS), in the `TLS_DIR` folder, and name them as the container sees them:

```sh
TLS_CERT_FILE=/data/tls/photos.crt
TLS_KEY_FILE=/data/tls/photos.key
```

### Behind a reverse proxy

A proxy such as Caddy, nginx or a tunnel is useful for a public domain. Point it at `http://127.0.0.1:10303`, which the Compose files publish for this machine alone.

### Moving from Caddy

Up to 0.7.0 the Compose files ran Caddy for HTTPS. To change over:

1. Create the `TLS_DIR` folder and hand it to UID 1000, as in [First start](#first-start). Without that the application does not start.
2. Take the new Compose file, and set `IMAGE_TAG` in `.env`, if you have it, to its release. Remove `SITE_ADDRESS`, `HTTP_PORT` and `CADDY_DIR` from `.env`; `HTTPS_PORT` keeps its meaning.
3. Run `docker compose up -d --remove-orphans`, with `-f deploy/compose.yaml` when running from the source. The old Caddy container holds the port until it is removed, so if the application cannot take the port, run the command again.
4. Accept the new certificate in the browsers, and in sync apps that use WebDAV. Pair phones again if they ask.

To keep Caddy, for example with a public domain, run it on its own and point it at `127.0.0.1:10303`. Plain HTTP on port 80, which `deploy/compose.yaml` redirected to HTTPS, is no longer served.

**A phone that is lost or no longer used.** Under Profile → Phones the owner sees each paired phone with its name, platform and last use, and disconnects it there; it stops working at once. Until then a lost phone can read its owner's photos, add more, tag them, rearrange the owner's albums and move photos to the trash, from which they can be restored. A phone that stays away from the server for 90 days stops working by itself; it stays in the list, marked as expired, until it is disconnected, and the app asks to connect it again. A phone that backs up never meets this. Removing the server in the app disconnects the phone too, if the server can be reached then.

## Operations

| Task | Command |
|---|---|
| Show container status | `docker compose ps` |
| Follow application logs | `docker compose logs -f app` |
| Stop | `docker compose down` |
| Update to a newer version | See [Updating](#updating) |
| Apply migrations by hand | `docker compose exec app magellanica-photos migrate` |
| Open psql | `docker compose exec postgres psql -U photos photos` |
| Dump the database now | `docker compose exec backup pg_dump --format=custom --file=/backups/manual.dump` |
| Make all previews again, and process failed photos again | `docker compose exec app magellanica-photos render-previews` |
| Check that the stored originals are intact | `docker compose exec app magellanica-photos verify-originals` |
| Copy the photos out under their own names | See [Exporting the library](#exporting-the-library) |

Migrations are also applied automatically each time the application starts.

`verify-originals` reads every file in the library, which takes long on a large one, and lists the damaged and the missing ones. Upload or import a good copy of such a file to replace it. It does not check the files of library folders.

Processing continues after a restart. A job that was running during a clean stop runs again shortly after the next start. A job that was running during a crash or power loss resumes after about 3 minutes.

### Logs

The application writes its log to the container output, which `docker compose logs app` shows. At the default `info` level, it holds errors, requests that failed or took over a second, and WebDAV requests that failed or took over a second. `debug` adds every other request. Set `LOG_FORMAT=json` to feed the log to a collector.

The first lines of a start name the version.

Docker keeps the application's log in five files of up to 10 MB, dropping the oldest.

### Job queue

The **Queue** section of the administration page shows the background jobs by kind: waiting, running, waiting for another attempt, and finished or failed in the last hour and day. Under it are the latest errors, with the photo each job worked on. It updates on its own while the page is open. Finished jobs are kept for a day.

### Making grid previews again

Preview settings apply to new photos. After changing the grid preview size, or after an update that changes how grid previews are made, queue new grid previews of all photos:

```sh
docker compose exec app magellanica-photos render-grid
```

The running server makes them in the background, from the viewer previews, after any new photos waiting for processing. Each photo keeps its preview format. Running the command again while jobs are waiting does not queue a photo twice. An open timeline picks up the new previews without reloading.

## Troubleshooting

Start with `docker compose ps` and `docker compose logs --tail=100 app media`. `app` shows `healthy` while the server answers and has its database.

| What you see | Where to look |
|---|---|
| The page does not open, `app` is `Restarting` | The last `fatal` line of `logs app` names the cause. `ping database`: PostgreSQL does not run, or the password in `DATABASE_URL` is not the one of the role. `permission denied`: a folder is not owned by the user of the container, see [First start](#first-start). `the database is at version`: an older version on a newer database, see [Going back](#going-back) |
| `app` is `unhealthy` | The database does not answer: see `logs postgres`. During the first start after an update it may still be migrating |
| Photos stay **Processing** and the queue shows them waiting | The **Media service** section of the administration page says whether the service is connected; if it is not, read `logs media`: its replicas must run and have the same `MEDIA_TOKEN`. Also check **Disk space**: jobs wait while a disk is under its reserve |
| Photos are marked failed | The queue on the administration page shows the errors. Fix the cause, such as the permissions of the library, then process them again with the button there or `render-previews` |
| Uploads are refused | The message names the reason; for a full disk see [Disk space](#disk-space) |
| No new database dumps | `logs backup`, and the date of the last dump on the administration page |

## Updating

The application applies database migrations when it starts, and they run forward only: the way back to an older version is a dump made before the update. TrueNAS has [steps of its own](#updates). With an image, in the folder of your `docker-compose.yml`:

1. Note the version that runs now, shown as in step 7: it is what you go back to if needed.
2. Dump the database. A name that starts with `photos-` would be removed in turn with the nightly dumps:

   ```sh
   docker compose exec backup pg_dump --format=custom --file=/backups/before-update.dump
   ```

3. Read [the changelog](../CHANGELOG.md) for every release after yours, up to the new one, beginning with **Before you update** where a release has it.
4. If those notes call for the new Compose file, download it from the release, and copy your own changes, such as a [transcoder](#video-copies), into it:

   ```sh
   cp docker-compose.yml docker-compose.yml.old
   curl -fsSL -o docker-compose.yml \
     https://raw.githubusercontent.com/magellanica-app/magellanica-photos/vX.Y.Z/deploy/compose.image.yaml
   ```

5. In `.env`, set `IMAGE_TAG` to the new release, such as `IMAGE_TAG=X.Y.Z`. The README's quick start sets it, and while it names the old release, `pull` brings nothing new. Without `IMAGE_TAG` you run the release that the Compose file names.
6. Pull the image and start it:

   ```sh
   docker compose pull
   docker compose up -d
   ```

7. Check the version: reload the page and look at the foot of the sign-in page, or under **Source code** in the account menu. A release shows as `vX.Y.Z-0-g<commit>`; in a build of `master`, the number counts the commits since that release. If the page does not open, see `docker compose logs app`.

From the source, make the same dump and read the changelog, then `git pull` and `docker compose -f deploy/compose.yaml up -d --build`.

### Going back

A version after 0.8.3 refuses to start on a database that a newer one has used. 0.8.3 and older do not check: they may start and go wrong later. So do not only change the version back: restore the dump made before the update.

1. Stop the application: `docker compose stop app`.
2. Set `IMAGE_TAG` to the old version, and put back the old Compose file if you replaced it. The tag of a release `vX.Y.Z-0-g<commit>` is `X.Y.Z`; that of a build of `master`, such as `vX.Y.Z-5-g<commit>`, is `sha-<commit>`.
3. Follow [Restoring](#restoring) with `before-update.dump`. The originals are in place already.

Photos added since the update are not in the restored database. Their files stay in the library, and uploading them again brings them back.

## Place names

The viewer shows coordinates until the places are loaded. An administrator presses **Load place names** under **Administration → Photo metadata**, or runs once:

```sh
docker compose exec app magellanica-photos load-places
```

On TrueNAS, open the shell of the app's `app` container and run `magellanica-photos load-places`.

It downloads about 220 MB from [geonames.org](https://www.geonames.org) (data licensed CC BY 4.0) into the cache volume, removes the files afterwards, and takes a few minutes. No coordinates are sent. The photos get their names within a few minutes, and new ones about a minute after processing; reload an open page to see them. Run it again to update the data, or after a release adds a language to the interface.

Without internet on the server, download `cities1000.zip`, `admin1CodesASCII.txt` and `alternateNamesV2.zip` from <https://download.geonames.org/export/dump/> elsewhere, put them in one folder the container can read, such as the import folder, and give it: `load-places /data/import/geonames`.

## Importing from a folder

For large collections, this is faster than uploading through the browser.

1. Copy the photos into the import folder on the NAS, in a subfolder per user if there are several.
2. In the web interface, as an administrator, open the account menu and choose **Import from folder**.
3. Choose the owner and the folder, and start the scan. One scan runs at a time, and it can be stopped.

The application reads the import folder as the user it runs as: UID 1000 with the compose files, and `apps` (UID 568) on TrueNAS. Files copied there by another user may not be readable by it. The scan then ends with errors, and its details list the files with "permission denied". Make them readable by that user, on TrueNAS for example in the Permissions editor of the dataset, and start the scan again.

The photos are copied into the library, and the source folder stays as it was. Keep a separate copy of the source. A finished scan can skip unsupported files or report problems. Verify that every photo and video you want to keep is available before removing any source files. You can scan the folder again after adding files: originals already in the library are not added twice. A scan reads every file in the folder each time, even on a repeat run, but writes only the new ones.

A scan does not bring back photos that the owner moved to the trash or deleted permanently. To get one back, the owner restores it from the trash or uploads the file through the browser.

Hidden files, symbolic links and folders whose name starts with `@` or `#`, such as `@eaDir` and `#recycle`, are left out, and so are the `.aae` files in which Apple Photos keeps its edits next to an exported original.

A scan first lists the files, waits for `IMPORT_STABLE_SECONDS`, and skips any file whose size or modification time has changed since. The report lists these files, and the next scan picks them up, so it is safe to start a scan while files are still being copied.

A scan continues after a restart, from where it stopped. After a clean stop, this happens shortly after the next start. After a crash or power loss, it can take up to 30 minutes.

### Google Takeout

To move a library from Google Photos, export it at [takeout.google.com](https://takeout.google.com) and copy the parts, `.zip` or `.tgz`, into the import folder as they are: there is no need to unpack them. An export that was unpacked already works too. Then choose **Google Takeout exports** under **Contents** in the scan form.

The import reads the JSON files Google puts next to the photos. A photo without a date of its own, or with one without a time zone, takes the date from Google, and a photo without a location takes the place added in Google Photos. Folders with an album's file become albums of the owner, found by their title, so importing again fills the same albums. Descriptions, favorites and the archive come across, and photos Google had in the trash go to the trash. An edited copy is shown over its original, and the owner can switch to the original in the viewer. **Album photos in the trash** chooses what happens to a photo of an album that the owner has already moved to the trash.

Several exports may sit in the folder together, such as an export of the whole library and later ones: a photo is added once, and the newest export's details win. The scan's summary counts the JSON files, the edited copies, the photos without JSON and the albums.

## Library folders

An import copies the photos into the library. A library folder is read where it is: the files stay in their folder, nothing is copied, and the application follows the folder as files are added, edited, moved and deleted there. This suits a share that another program works in, such as the folder of a Lightroom Classic catalog's originals and exports, where copying would double the space the files take.

Put the folders under `FOLDERS_DIR`, which is mounted at `/data/folders`, read-only by default, and as an administrator open **Library folders** in the account menu. Choose the owner, a folder and how often to scan it, which is every 10 minutes by default and at least a minute. The first scan reads every file once and can take a long time for a large share; later scans read only the folders and the files that changed, by size and modification time. **Scan now** starts one at once. A file that changed within the last minute may still be being copied: the page counts it as such, and it is read a minute or two later, without waiting for the interval. The photos belong to the owner like any other: the library folder only says where their files are, and other users see them through albums and shares.

Use library folders when you want to keep your own file names and folder structure: copy or sync the photos to the share with a tool of your choice, rather than upload them to the application, and the files stay readable without it. Photos uploaded in the browser or over WebDAV, and imported ones, are stored under names made from their content. Albums, tags, favorites and descriptions set in the application are kept in the database only, for library folder photos too; [export](#exporting-the-library) writes them out.

- **Edits.** A file that changes at the same path stays the same photo, with its albums, tags and shares, and its previews are made again. If the picture is the same, as after a keyword was added in Lightroom, a turn made in the application and the faces with their names stay; with another picture both start over. A file whose new content is another photo of the owner is not merged into it: the page lists it under **Problems**.
- **Moves.** A file that appears at a new path when the old one is gone, in this folder or in another of the owner's, is the same photo moved. Nothing is processed again.
- **XMP files.** What Lightroom, digiKam or Immich wrote in an `.xmp` file next to a photo is read too, see [XMP files](#xmp-files), and so are the keywords inside the photo's own file.
- **Missing files.** A file that two scans in a row do not find sends its photo to the trash, where it shows "the file is not available" and keeps its previews. When the file comes back, the photo comes out of the trash, unless its owner put it there. Of a RAW and JPEG shown as one photo, either file can go alone: a JPEG whose RAW went stays with its albums and tags and is shown without a RAW, and a RAW whose JPEG went is shown in its place, with the same albums and tags, while the JPEG goes to the trash. When the file is back, the two are one photo again. If an identical copy of the file lies elsewhere in a library folder, the photo is read from the copy and goes nowhere. A folder that cannot be read or lists no files, as an unmounted share does, stops the scan without marking anything.
- **Deleting.** Moving a photo to the trash never touches its file, and neither does deleting it permanently, unless you turn on [deleting files](#deleting-files). A photo deleted permanently whose file stayed stays deleted even if its file is edited later. If the file goes from the folder too, so that two scans in a row do not find it, and then comes back, it is added as a new photo, without the albums and tags it had here. A copy of a file the owner already has is skipped, and **Files** lists these and the files that are not photos or videos, such as PSD, which are read again only when they change.
- **History.** **Files** opens with what the scans found, the latest first and for any period: files added, changed, moved, missing and back, skipped or unreadable, the `.xmp` files read, and the files the application deleted. It says what happened to a file in the folder, not which program did it, and a file whose time alone changed is left out. The history is kept until you choose **Clear history**, which touches no file or photo, or remove the folder. Other tabs show the problems, the duplicates and the files that are not photos as they are now.
- **Links.** Symbolic links are not followed: a link left in the share is skipped when scanning, and a file swapped for a link stops being readable. This is not a defense against somebody who can write to the share and means harm, who could still race the programs that read a file. A library folder's share may be written only by its owner and by administrators.
- **Finding its photos.** Under **Filters** on the timeline, choose the folder or one of its subfolders. Only the owner of the photos sees these.
- **Removing a folder.** **Remove** takes the folder's photos out of the application, with their albums, tags and descriptions, and touches no file. Added again, the folder brings the photos back as new ones, except those you deleted permanently. A folder that is only taken out of the volumes keeps its photos in the application, with previews but no originals, until it is mounted at the same path again.

On Linux, the application reads the folder as the user it runs as, UID 1000 or `apps` (568), so it needs read access there. On TrueNAS, files that a Mac writes to the share over SMB get their permissions from the dataset's ACL: give `apps` an inheritable entry that can read and traverse, or every new file shows up under **Problems** as unreadable. The originals in a library folder are not in the nightly dump or in the library's snapshots: back them up with the share. The dump holds only which file is which photo.

### Deleting files

By default the application never changes a library folder. It can delete files there when you delete a photo permanently, so that you can clean up a Lightroom folder from any browser:

1. Make sure you can get a file back: take snapshots of the share, as nothing else keeps a copy.
2. Give the user the application runs as, UID 1000 or `apps` (568), the right to change the folder: on TrueNAS, an inheritable **Modify** entry in the dataset's ACL.
3. Set `FOLDERS_MODE=rw` in `.env`, or on TrueNAS remove `:ro` from the `/data/folders` volume of `app`, and recreate the containers. `/data/ro/folders`, `media` and the transcoder keep reading only. A share mounted by itself, such as at `/data/folders/lightroom`, needs a second volume too, `:ro` at `/data/ro/folders/lightroom`. An older Compose file or YAML also needs `FOLDERS_RO_DIR` and its volume, as in the current one: without them the application does not start.
4. In **Library folders**, turn on **Delete files** for the folder.

Moving a photo to the trash still touches nothing. **Delete** and **Empty trash** on the trash page list every file that will go: the photo's own, the RAW or video hidden under it, and their `.xmp` files unless another file of that name stays. Identical copies elsewhere stay, and are listed. Files of photos that were in the trash before you turned this on go only if you tick a box. A paired phone cannot delete permanently.

A photo stays in the trash, and the dialog says why, when its folder is not available, or its file has changed or moved since the last scan or cannot be deleted. Scan the folder and try again.

A deleted file that you bring back from a snapshot stays out of the application, as a scan does not undo a permanent deletion; upload it in the browser to have it there again.

**In Lightroom Classic**, a deleted photo shows as missing. Choose **Library > Find All Missing Photos**, look through the list and remove the photos from the catalog, which also drops their edits kept there. Do this only while the share is connected, or every photo on it is missing.

## XMP files

A scan of a library folder and an import from a folder read the `.xmp` file next to a photo, as written by Lightroom Classic for RAW files, digiKam, darktable or Immich. Files sent from the browser or over WebDAV are read without one.

- **What is read:** the keywords, as tags, and the description. The date and the place are taken only when the photo's own file has none. Ratings, color labels and the edits of a RAW are not read: to show a photo as Lightroom does, export a JPEG next to the RAW, with the same name and all metadata, and the two are shown as one photo.
- **Which photo:** `IMG_1234.JPG.xmp` belongs to `IMG_1234.JPG`. `IMG_1234.xmp` belongs to the RAW of that name or, without one, to the only photo of that name. The tags and the description of a RAW show on the JPEG above it too; its date and place do not.
- **Changes:** a library folder's scan reads an `.xmp` file again when it changes; an import reads it each time. A keyword removed from the file is removed from the photo, also when you had added the same tag in the application. A description that changes in the file replaces the one in the application, also one you wrote there. What else you did in the application stays: tags you added that the file never held, tags you took off, and a description you wrote or cleared while the one in the file is the same. The first time a file is read, a description from before this version stays too. Deleting the `.xmp` file changes nothing.
- In a library folder, a file skipped as a copy of a photo you already have does not get its `.xmp` file read.
- The files are only read. To bring changes made in the application into Lightroom, use [the plugin](#lightroom-classic).
- A file that cannot be read is listed under **Problems** of the library folder, or in the details of the import, and the photo is added without it.

Lightroom Classic writes these files when **Automatically write changes into XMP** is on in the catalog settings. For JPEG, DNG and TIFF it writes inside the photo's file instead, see below.

### Keywords inside the photo's file

The keywords and the description that a program wrote into the photo's own file are read from every photo, however it was added, but not from videos.

- **Changes** follow the rules above: when the file changes in a library folder, a keyword removed from it is removed from the photo, and what you did in the application stays.
- **Together with an `.xmp` file,** the tags are those of the `.xmp` file if it has any, otherwise those inside the photo, and the same goes for the description. Removing the last keyword from the `.xmp` file therefore brings back the ones inside the photo.
- **Of a RAW and JPEG shown as one photo,** the RAW decides about a keyword that both hold: removed from the RAW or its `.xmp` file, it is removed from the photo even if the JPEG was not exported again. A keyword that only the JPEG holds stays until it leaves the JPEG.
- **Photos already in the library** when this was added get their keywords when their file changes or their previews are made again.
- **What is read:** the XMP keywords and description, or without them those of IPTC. The EXIF description is left out, as many cameras write their own name there.
- A description from a Google Takeout import replaces the one inside the file.

## Lightroom Classic

When the originals of a library folder are also in a Lightroom Classic catalog, a plugin brings the tags and descriptions changed in the application into that catalog each time Lightroom starts. It changes keywords, captions and, for photos deleted in the application, the flag. It never changes develop settings and never deletes a file or a photo. The plugin is for macOS; it has the parts for Windows too, but nobody has tried them yet.

**Setting it up**

1. In Lightroom's catalog settings, on the **Metadata** tab, turn on **Automatically write changes into XMP**. Without it the changes made in Lightroom do not come back to the application.
2. Copy the folder `lightroom/Magellanica.lrplugin` of this repository to the computer with Lightroom, to a place where it stays. In Lightroom choose **File > Plug-in Manager > Add** and select it.
3. In the application open your profile, **Lightroom Classic**, and choose **New token**. Keep the dialog open: the token is shown once. Open the application over its own HTTPS for this, and the dialog also shows the **Server key**, which the plugin needs when the computer does not trust the certificate of the server. Through a reverse proxy no key is shown.
4. In Lightroom choose **Library > Plug-in Extras > Magellanica settings**. Enter the address, which has to begin with `https://`, the token and the server key, then say where each library folder is on this computer. Clear the box of a folder that is not there.

The first time the plugin lists the changes and asks. Later it applies them at each start without asking and shows for a moment how many photos changed. **Library > Plug-in Extras > Get edits from Magellanica** does the same at once. Back up the catalog before the first run.

- **Tags from before this version** are not among the changes. **Write existing tags** in the profile adds them, after showing how many photos they concern.
- **A caption** that was changed in Lightroom too is kept there, and the plugin names the photo. The next scan of the folder brings it to the application, in place of the description there.
- **Photos that are not in the catalog** are named once and looked for again at each start. Of a RAW and its JPEG, Lightroom shows only the RAW unless told otherwise, so the JPEG is not missed then.
- **Keywords** are matched without regard to case. A new one is put at the top level of the keyword list. Lightroom does not take a name with a comma; such a tag is named and left out.
- **Photos deleted for good in the application,** with **Delete files** off, are marked as rejected and put into the collection **Deleted in Magellanica**. Open that collection, look through it and choose **Photo > Delete Rejected Photos**. In another place the command also takes the photos you rejected yourself.
- **Several catalogs or computers** each keep their own place in the list of changes. The profile shows how far each has come. A catalog restored from a backup gets the later changes again.
- **When the server's key changes,** the plugin stops and says so. Make a new token and enter it with the new key.

**When the files are synchronized,** for example with Syncthing, let them go one way: **Send Only** on the computer with Lightroom, **Receive Only** on the server, and leave **Delete files** off for the folder, which then needs no right to write. With it on, a photo deleted in the application loses only the server's copy of its file, and the plugin is told nothing, so the photo stays in Lightroom. Do not synchronize the catalog itself (`*.lrcat*`, `*.lrdata`). Keep snapshots of the folder on the server, as a deletion by mistake is repeated there.

On a NAS that gives files its own permissions, such as TrueNAS with ACLs, also turn on **Ignore Permissions** for the folder in the Syncthing of the server, under **Edit > Advanced**. Otherwise Syncthing may take the files for changed there, and a photo deleted in Lightroom comes back on the server as a file with `.sync-conflict-` in its name, which the next scan may add as a new photo. A sign of it is **Locally Changed Items** on the folder, listing files nobody touched. If the list stays after a rescan, take a snapshot, look through the list and choose **Revert Local Changes**: it makes the folder as it is on the computer and deletes what is not there.

## Exporting the library

The `export` command copies the originals into an empty folder under their own names, to take them to another program. It changes nothing in the library. The folder needs room for a copy of every photo and must lie outside the folders of the application:

```sh
mkdir /path/to/export
sudo chown 1000:1000 /path/to/export
docker compose run --rm -v /path/to/export:/data/export app magellanica-photos export /data/export
```

Add a login at the end to export one user. On TrueNAS, create the folder for the user `apps` (568), add `- /mnt/pool/export:/data/export` to the `volumes` of `app` in the YAML, and run `sudo docker exec <app container> magellanica-photos export /data/export`; take the line out afterwards.

Each user gets a folder:

```
anna/
  Albums/Trip/IMG_1234.HEIC
  Albums/Trip/IMG_1234.HEIC.xmp
  No album/2026/12/IMG_1300.JPG
  library.json
```

- **Albums.** A photo in several albums is in each of their folders. The copies are hard links to one file, so they take its room once, and a change to one changes all. Where the target has no hard links, as on exFAT, they are separate files. Only the user's own photos are exported: those that others added to an album are counted, and photos added to somebody else's album go where they would without it.
- **Names.** Of two files with one name in a folder, the second becomes `IMG_1234_1.HEIC`; names that differ only in case count as one. A RAW and its JPEG, and the two files of a Live Photo, get the same number. Characters that some systems do not allow become `_`. The command lists the names it changed.
- **XMP files** hold the tags and the description, and the date and the place where they came from an import, a phone or another XMP file and are not in the file itself. A RAW gets `IMG_1234.xmp`, where Lightroom looks for it. Changes made in Lightroom to a photo in a library folder are in the XMP next to the original there, which is not copied.
- **`library.json`** lists the albums and the photos with all of the above, and what XMP has no common field for: favorites, the archive, turns made in the application, and which file belongs to which.
- **Left out:** the trash, people and sharing.

An export that was stopped goes on when the command is run again with the same folder. If the library has changed since, start with an empty folder: files whose place changed would stay in the old one too. Originals that are missing or damaged are listed, and the command then ends with an error; run it again once they are repaired. A finished export is never written over: choose an empty folder for a new one.

To export from a backup, [restore](#restoring) it first.

## Uploading from a phone over WebDAV

Sync apps such as PhotoSync and FolderSync can upload photos to `https://<address>/webdav/`, or `https://<address>:10304/webdav/` when [running from an image](#running-from-an-image).

FolderSync needs HTTPS: given an `http://` address, it still tries TLS and reports "unable to parse TLS packet header". With a self-signed certificate, turn on "Allow self-signed certificate" in the account settings.

1. In the web interface, open **Profile**. Under **Upload from a phone**, choose **New app password** and name the device.
2. In the app, add a WebDAV server with the address, your login and the app password. The account password does not work there.
3. Set the app to upload only. Photos and videos are accepted, other files are refused. The video of an iPhone Live Photo is paired with its photo and plays as its motion, as long as the app keeps Apple's `ContentIdentifier` tag in both files.
4. To sort uploads into albums, give each folder pair in the app its own server folder, such as `/Camera` and `/Telegram`. Then, under **Albums for folders** in the profile, choose **Link a folder** and pick the folder and the album. A folder can be linked before the app creates it, and `/` links the whole tree.

Files deleted in the app, or by the app's sync, disappear from the WebDAV folder and stay in the library. Photos in the trash stay there when the app sends them again. A photo can be up to 512 MiB and a video up to 4 GiB. A picture over `MAX_MEGAPIXELS` (250) is kept and marked as failed, and an upload that stops, or brings less than 16 KiB in a minute, ends with an answer of 408.

## Live Photos

A Live Photo plays its motion only when both of its files reach the library, the photo and the MOV video. They pair in either order, from any of the upload paths.

- **From an iPhone,** upload over [WebDAV](#uploading-from-a-phone-over-webdav) with an app that sends a Live Photo as its photo and its video.
- **From a Mac,** select the Live Photos in Photos and choose **File → Export → Export Unmodified Original**. This gives `IMG_0001.HEIC` and `IMG_0001.MOV`. Upload both through the browser, or import the folder.
- **Uploading through the browser's file picker** brings only the photo. The picker on macOS and on the iPhone hands a web page the still image alone, often converted to JPEG. Such a photo pairs later if its MOV is uploaded too.

The picker also exports a video anew each time it is chosen, with the export time written into the file. So the same video chosen twice from Photos is stored twice, as the two files differ. Videos chosen from the Finder, or exported once, are recognized as duplicates.

Revoke a password in the profile if a device is lost. A change of the account password leaves app passwords and paired phones connected, unless **Disconnect phones and WebDAV apps** is chosen; it is chosen by default when an administrator resets the password. Whoever has it can upload photos as that user and download the originals uploaded over WebDAV, but not log in to the web interface.

The server logs a WebDAV request with its method, status, duration and the user's number, never its path, login or agent. An app password is 100 random bits and cannot be guessed, so the application does not limit wrong ones; limit the rate of requests to `/webdav` in the proxy if the server is public.

## RAW photos

Upload NEF, NRW, CR2, CR3, ARW, DNG (including Apple ProRAW), RAF, ORF, RW2, PEF, SRW and Phase One IIQ through the browser, WebDAV or an import. Run a new folder or Takeout import to pick up RAW files counted as unsupported by an earlier version. An IIQ holds only a tiny preview of its own, so its previews always come from a full decode.

For the viewer, the server uses the camera's largest embedded JPEG if it reaches the configured viewer size. Otherwise the server uses LibRaw 0.22.3. Mosaic sensors above 120 MP and up to 240 MP use half-size processing, and no sensor above `MAX_MEGAPIXELS` is decoded. Larger files and files with unsupported formats or missing camera colour data can still show an embedded JPEG. If neither source works, the photo reports a processing error. The download button saves the original.

A full decode holds memory in proportion to the sensor: about 1.4 GB for 61 MP and 2.4 GB for 102 MP. The [media service](#media-service) does the decoding, one file in a replica, each limited to 1.5 GB (`MEDIA_MEMORY_LIMIT`), so a decode that goes wrong cannot take the NAS's memory. A process that goes over the limit is stopped and the photo is tried again; a RAW file is then shown from the preview the camera put in it, however small. Where the application reads the files itself, only one full decode runs at a time, whatever `WORKERS` is, and the limit that counts is `MEMORY_LIMIT`: allow 4 GB for large sensors. To see whether a container went over its limit, run `docker inspect <container> --format '{{.State.OOMKilled}}'`; `docker stats` shows the current use and the limit. Its figure includes the cache of recently read files, which the kernel gives back when needed; the process's own memory is the `anon` line of `docker exec <container> grep -E '^(anon|file) ' /sys/fs/cgroup/memory.stat`. Memory freed after a decode often stays with the process, so the use seen after an import is not a leak. The image sets `MALLOC_ARENA_MAX=2`, which keeps glibc from holding freed memory in one arena per thread: the process held 680 MiB after hashing the previews of a whole library without it, and 120 MiB with it while an upload of many photos was processed.

A RAW and JPEG from the same owner are paired if the base name, capture time including sub-seconds, and camera make and model match. The files can come from different directories or uploads. The JPEG stays in the library view. Its owner can switch to RAW in the viewer. Both files go into and out of the trash together.

## Search and people

Search by description, similar photos and People need the ML service. Without it the library works as before. It runs as a container next to the application or on another machine of the home network.

The image is `ghcr.io/magellanica-app/magellanica-photos-ml`, with the same tags as the application's; it is published from release 0.9.0. For `linux/amd64` it can also run the model with OpenVINO on an Intel processor or its graphics. It has no CUDA: on a computer with an NVIDIA card or on a Mac, run it from source, as below.

Time for a photo, measured on an Intel N150, without faces:

| | A photo |
|---|---|
| PyTorch, the default | 4.6 s |
| `ML_OPENVINO=CPU` | 4.5 s |
| `ML_OPENVINO=GPU` | 0.8 s |

Finding faces adds about 1.5 s a photo. Allow the container 4 GB of memory: with OpenVINO on the graphics it took at the most 4.2 GB on the first start, which converts the model, and 2.6 to 2.8 GB while processing after that. The first start also downloads the models from Hugging Face, about 1.5 GB for search and 40 MB for faces, and the service answers only after that.

### Next to the application

With the Compose file, add to `.env`, and run `docker compose up -d`:

```sh
COMPOSE_PROFILES=ml
ML_URL=http://ml:8090
ML_TOKEN=<change-me>
# On an Intel N150 or another processor with graphics, also uncomment devices and
# group_add of the ml service in the Compose file:
# ML_OPENVINO=GPU
```

On TrueNAS, create a dataset `ml-cache` owned by the user `apps` (568), add to the `environment` of `app`:

```yaml
      ML_URL: http://ml:8090
      ML_TOKEN: <change-me>
```

and add the service under `services`. Leave out `ML_OPENVINO`, `devices` and `group_add` without Intel graphics; the group is what `stat -c %g /dev/dri/renderD128` says.

```yaml
  ml:
    image: ghcr.io/magellanica-app/magellanica-photos-ml:0.9.0
    restart: unless-stopped
    read_only: true
    tmpfs:
      - /tmp:size=256m
    cap_drop: [ALL]
    security_opt: ['no-new-privileges:true']
    environment:
      ML_TOKEN: <change-me>
      ML_FACES: '1'
      ML_OPENVINO: GPU
    group_add:
      - '107'
    devices:
      - /dev/dri/renderD128:/dev/dri/renderD128
    deploy:
      resources:
        limits:
          memory: 4G
    volumes:
      - /mnt/pool/magellanica/ml-cache:/cache
```

### On another machine

Start the service there with a token, and with `ML_FACES=1` for People. From source, as described in the [development guide](development.md#ml-service):

```sh
ML_TOKEN=<token> ML_FACES=1 make ml
```

or from the image:

```sh
docker run -d --restart unless-stopped -p 8090:8090 -e ML_TOKEN=<token> -e ML_FACES=1 -v ml_cache:/cache ghcr.io/magellanica-app/magellanica-photos-ml:latest
```

Then set `ML_URL` to the service's address, such as `http://mac.local:8090`, and `ML_TOKEN` to the same token for the application, in `.env` or in the TrueNAS YAML under `app` → `environment`, and restart it. The application finds the service within 30 seconds. The administration page shows the progress of search, and People fill in from the photos already in the library. Old and faded photos where no face is found at once are checked again with stretched contrast, which also finds faces in flowers and leaves; such faces join People only from the confidence set under People on the administration page (0.75 by default, lower it for a library of film scans). Update the ML service together with the application: People pause until it reports face scores.

The token travels over plain HTTP, and face vectors are biometric data, so keep the service on the home network. The application logs a warning at each start while `ML_URL` or `TRANSCODER_URL` is an `http` address of another machine (not loopback, not a service of the same compose network); it still works.

## Signing in with a provider

Besides a login and a password, people can sign in through an OpenID Connect provider: Google, or one you run yourself, such as Authelia, Authentik or Keycloak. A button for each provider appears on the sign-in page. The password form stays, and it is the way in for an administrator when a provider is down.

Register the application with the provider as a web application, with this redirect address, built from the address you open the application at:

```
https://photos.example.org/api/v1/auth/oidc/1/callback
```

The number is the provider's own: `1` for `OIDC_1_*`, `2` for `OIDC_2_*`. Then set these in `.env` next to the Compose file:

| Variable | Purpose |
|---|---|
| `PUBLIC_URL` | The address people open the application at, without a path. The redirect address is built from it, so it must match what the provider has registered, character for character |
| `SESSION_SECRET` | At least 32 random characters, such as the output of `openssl rand -hex 32`. It signs the cookie that carries a sign-in between the application and the provider. Changing it only cancels the sign-ins in progress |
| `OIDC_1_ISSUER` | The provider's issuer address. For Google it is `https://accounts.google.com`; for the others, the address its documentation gives, where `/.well-known/openid-configuration` answers |
| `OIDC_1_CLIENT_ID`, `OIDC_1_CLIENT_SECRET` | From the provider's registration of the application |
| `OIDC_1_NAME` | The label of the button. Defaults to "Single sign-on" |

`OIDC_2_*` sets a second provider in the same way. The application refuses to start when a provider is set without `PUBLIC_URL` and a long enough `SESSION_SECRET`, and says which is missing.

Google accepts only redirect addresses on a public domain over HTTPS, apart from `localhost` for trying it out, so an installation reached by an IP address or `truenas.local` cannot use it. A provider you run yourself has no such limit, but the application must trust its certificate: a provider with a certificate from a private authority is not accepted yet.

On the administration page, **Sign-in** decides who may use a provider:

- **A first sign-in creates an account** is off by default. Without it only people whose accounts already exist can sign in, after an administrator or they themselves linked the provider to the account in the profile. With it on, anyone the provider admits gets an account with the role user, which makes the installation open to everyone who has a Google account unless the list below narrows it. It is meant for a public demo.
- **Addresses and domains** narrow account creation to people whose provider-verified email is on the list, such as `family.example` or `anna@gmail.com`.
- **Passwords only for administrators** closes the password form to everyone else.

An account made through a provider has no password; its login comes from the provider's username, else from the part of its email before the at sign, else from its name, with a number added when the login is taken. Linking a provider to an account that exists is done by the account's own user, signed in with the password, in the profile, so that a provider which lets anyone claim an address cannot take an account over.

An account made through a provider can set a first password in its profile, so that it has a way in when the provider is down and can turn on two-factor sign-in. The profile sends the user to the provider to sign in again, and a password is accepted for five minutes after the provider confirms it is the same account that is linked here. Providers that ignore the request to ask again (the application sends `prompt=login` and `max_age=0`, and checks `auth_time` when the provider sends it) count the existing sign-in, so for them this proves only that the session and the provider's own session belong to the same person.

## Demo mode

`DEMO_MODE=true` is for a public demo that anyone may try, not for a home installation. Every visitor signs in through a provider and gets an account of their own, so a provider must be set as above. In this mode the sign-in settings are fixed (accounts are made for anyone the provider admits, passwords only for administrators), sharing and public links are off, a visitor sees no other login, files are not taken in pieces, an account holds at most 100 files and 300 MB, and the instance makes at most 60 accounts besides administrators. Wipe the data on a schedule, as the demo's operator does; nothing in the application removes accounts.

An app store asks for a login and a password with which its reviewer can try a mobile app. `DEMO_REVIEWER=<login>` names one account of the demo that signs in with a password and may make app passwords; in everything else it is a visitor. No visitor is given that login. An administrator creates the account with the role of a user, a long random password and a login that is not easy to guess, as wrong passwords slow a login down for everybody who uses it. Uploads over WebDAV are not counted against the demo's limits, so give these credentials to reviewers only. If the data is wiped by restoring a dump, take the dump with the account and its app password in it.

## Public links to albums

The owner of an album makes a link in the album's menu, **Public links**. Anyone with the link sees the album with no account: its name and its photos, those added by other users included, as previews, and its videos play. They do not get the originals, the file names, camera details or places: the previews carry no EXIF, a video plays without its container's metadata (its H.264 copy, or a version repackaged without the tags, which is made the first time it is played and shows "The video is being prepared" until then), and the page is given only the date taken. A link may expire after 7 to 365 days and may have a password, which visitors enter once (it holds for 12 hours). An album has at most 10 links. Revoking a link closes it at once, as does deleting the album or disabling its owner. Photos in the trash or still being processed are not shown.

Set `PUBLIC_URL` in `.env`, as for [signing in with a provider](#signing-in-with-a-provider), to the address visitors reach the application at, such as `https://photos.example.org`. The link shown to the owner is built from it, never from the headers of a request. Without it the link is built from the address the owner has the page open at, which a home address (`truenas.local`, an IP address) makes useless outside the house, and the dialog says so.

**What a tunnel or proxy should open.** Visitors need only three groups of paths, so a tunnel or proxy that faces the internet can pass those and refuse the rest, and the rest of the application, the sign-in page included, stays reachable from home only:

| Path | What it is |
|---|---|
| `/s/<token>` | The page |
| `/api/v1/public/<token>/...` | What the page reads: the album, its photos, previews and videos |
| `/assets/...` | The application's scripts and styles |

For a Cloudflare Tunnel set by a configuration file, give the public name only those paths and everything else a 404. `path` is a regular expression:

```yaml
ingress:
  - hostname: photos.example.org
    path: ^/(s/|api/v1/public/|assets/)
    service: http://127.0.0.1:10303
  - service: http_status:404
```

You then open the application itself from home, at its home address, and the public name serves only links. Without such a filter the whole application, with its sign-in page, is reachable by the public name, as it is for the public demo.

These versions take room in `CACHE_DIR`. `CLEAN_CACHE_MAX` (20G by default) bounds their total, and those played longest ago are removed to make room, to be made again when next played; `CLEAN_MIN_FREE` (1G by default) is the space they always leave free on the cache's disk. A video that does not fit now shows "This video cannot be played" until there is room, and the next request tries again. Set them under `app` → `environment` in the TrueNAS YAML, such as `CLEAN_CACHE_MAX: 50G`.

A video whose version without metadata could not be made, because its file is broken, shows "This video cannot be played" to visitors and to other users. Once the cause is fixed, let it be tried again with `UPDATE photos SET clean_video = NULL WHERE clean_video = 'failed'` in the database.

**Limits.** A link's token is 43 random characters, and an unknown, expired or revoked link all answer 404, so one cannot be told from another. Wrong passwords of one link slow down (after 5 wrong, 30 seconds and then longer), counted for the link whatever the address, unlike [those of a login](#wrong-passwords). Nothing else limits the requests of visitors, so put a rate limit in front when the public name is open to everyone: Cloudflare's rules do it without changes here. A visitor can save a photo's preview and the video that plays, as with any page; what a link withholds is the original file and its metadata, not the picture.

## Wrong passwords

After 5 wrong passwords for one login from one address, that address waits 30 seconds, then longer, up to 15 minutes. After 50 wrong passwords for one login from all addresses together, the login waits in the same way for everyone. The right password clears only the count of its own address; the count over all addresses stays. Counts are forgotten after an hour without a wrong password and after a restart; addresses are kept in memory only, and an IPv6 address counts by its /64.

Behind a proxy or tunnel the application sees the proxy's address, so all visitors count as one, and anyone can make a login wait for the others. To count visitors apart, and to make an address wait after 100 wrong passwords over any logins, name the header in which the proxy gives their address: `CLIENT_IP_HEADER=CF-Connecting-IP` behind Cloudflare, or a header your proxy sets with exactly one address, such as `X-Real-IP` with nginx's `proxy_set_header X-Real-IP $remote_addr;`. Set it only when the application can be reached through that proxy alone, as anyone who reaches it another way can put any address into the header and is then held back only by the count over all addresses.

## Two-factor sign-in

A user can ask for a code from an authenticator app (Google Authenticator, Aegis, 1Password and the like) after the password. It is off until the administrator sets `TOTP_KEY` in `.env` next to the Compose file:

```sh
openssl rand -base64 32
```

`TOTP_KEY` is at least 32 characters. The application keeps each user's secret encrypted under it, so it cannot be turned on without it, and the application refuses to start when it is set to something shorter.

**Keep a copy of `TOTP_KEY` apart from the database dumps,** for example in a password manager: whoever has both can read the secrets. A dump restored on another machine without the key cannot open the secrets. At start the application finds the users whose secret it cannot open, turns two-factor sign-in off for them, so that they are not locked out, and writes a warning with their logins. Starting without `TOTP_KEY` at all does the same for everyone, so a key lost from `.env` by mistake leaves passwords alone protecting the accounts until each user sets it up again. Changing the key has the same effect.

Each user turns it on in the profile: scan the picture or type the key into the app, enter a code to confirm, and save the ten recovery codes, which are shown once. A recovery code signs in once when the app is lost. Turning it off asks for the password and a code. If both the app and the codes are lost, an administrator resets it on the users page, and the user signs in with the password alone and sets it up again.

It applies to the password form only. A sign-in through a provider is not asked for a code, as the provider answers for the second factor, and WebDAV app passwords are random and can be revoked per device. After 5 wrong codes for one user the code step waits 30 seconds, then longer, as the password form does. The wait is kept in memory, so a restart clears it. An authenticator code works once, and the code of the time step that turned it on is spent, so wait for the next code when signing in right after.

## Uploads in pieces

A phone can send a large file in several requests and go on after a broken connection (the [tus protocol](https://tus.io), under `/api/v1/device/uploads`). Until the file is complete it waits in `LIBRARY_DIR/tmp/uploads`; a daily job removes what had nothing sent to it for 14 days, and one user can have at most 20 unfinished uploads of 20 GB together. `RESUMABLE_UPLOADS=false` turns this off. It is always off in [demo mode](#demo-mode), where a limit on the size of a request keeps large files out. A reverse proxy in front of the application has to pass the `PATCH` and `HEAD` methods and the `Upload-` and `Tus-` headers.

## Disk space

The application keeps a reserve of free space on its volumes, 1 GB by default. Administrators change it in **Administration → Disk space**, which also shows the free space of each volume and what uses it. `DISK_RESERVE` sets a floor the setting cannot go below; set it in the environment of both `app` and `backup`. A volume is marked as running low when less than twice the reserve is free.

Below the reserve:

| Volume | What waits or is refused |
|---|---|
| `LIBRARY_DIR` | Uploads, over the web, WebDAV and from a phone, are refused; imports pause |
| `CACHE_DIR` | Uploads are accepted, but their previews and video copies are made only once there is room. Until then a new photo does not show in the lists |
| `BACKUP_DIR` | The nightly dump is made once there is room, counting a dump as large as the last one |
| `POSTGRES_DIR` | Uploads, imports and background work |

Deleting permanently and emptying the trash work all the time. Nothing new is written to the import and library folders, so they are shown and never stop anything.

The `backup` service measures `BACKUP_DIR`, and the database's disk through an empty directory, `space-probe`, inside `POSTGRES_DIR`, which gives it no access to the database files. It reports every minute; without a recent report a volume shows no data and stops nothing.

## Backups

| What | Where | How |
|---|---|---|
| Database | `BACKUP_DIR` | Dumped every night by the `backup` container |
| Originals | `LIBRARY_DIR` | Snapshots of the folder, for example ZFS snapshots on TrueNAS |
| Originals in [library folders](#library-folders) | `FOLDERS_DIR` | With the share they live in, not with the library: the dump knows only which file is which photo |
| Previews | `CACHE_DIR` | Not backed up. After a restore, `render-previews` makes them again from the originals |

Back up the dumps and the originals together, and keep a copy off the NAS: a snapshot on the same pool does not survive the loss of the pool. On TrueNAS, add a periodic snapshot task for the `backups` and `library` datasets that runs daily, shortly after `BACKUP_TIME`, and a replication task to another disk or machine.

### Nightly dumps

The `backup` container runs `pg_dump` every day at `BACKUP_TIME` in the `TZ` time zone. It writes `photos-YYYY-MM-DD-HHMM.dump` in the PostgreSQL custom format and keeps the latest `BACKUP_KEEP` of them, at least one. A new dump is checked before an older one is removed. A night that was missed, as with the NAS off, is made up at the next start, and a failed dump is tried again every hour. No dump is made of a database without users, so that a new or lost database does not push out the good ones. **Administration → Disk space** shows the last dump and warns when it is older than two days or the service has stopped. Its log shows each dump with its size, or the error:

```sh
docker compose logs backup
```

A dump made by hand, as in [Operations](#operations), is kept as long as its name does not start with `photos-`.

The nightly dumps are readable by root alone, as they hold password hashes, link tokens and the places of photos: copy them elsewhere with `sudo`. A dump made by hand, and files made before this, keep wider rights. On an installation that exists, close them and `.env` once: `chmod 600 .env` and `sudo chmod 600 data/backups/*.dump`, with your `BACKUP_DIR` if you set one.

The dump and the snapshot of the originals are taken at different times. A photo uploaded in between has an original but no record after a restore, which is harmless: uploading it again reuses the original. A photo permanently deleted in between has a record but no original, and shows as failed after a restore. Taking the snapshot shortly after the dump keeps this window small.

### Restoring

This works on the same installation or on a new one. Use the same version of the application or a newer one: migrations run forward only, so a newer version upgrades an older dump when it starts. On a new installation, first get the Compose file, write `.env` and create the folders, as in [Running from an image](#running-from-an-image) (from the source, [First start](#first-start)), and do not start anything yet.

1. Restore the originals into `LIBRARY_DIR` from the snapshot, unless they are intact. Then hand the library to the user the application runs as, UID 1000 (568 on TrueNAS), with your `LIBRARY_DIR` in place of `data/library`:

   ```sh
   sudo chown -R 1000:1000 data/library
   ```

   Files that another user copied are otherwise closed to the application: it does not start, or cannot read and add photos. Empty `CACHE_DIR`, but keep the folder itself and its owner, as every preview is made again.

   The application marks its library folder with `originals/.magellanica-library` and does not start when the database lists photos and neither the marker nor any of their files is there, as when the disk is not mounted. If the originals are really lost and you want to upload them again, create that file by hand, empty, owned by the user the application runs as.
2. Copy the dump into `BACKUP_DIR`, creating the folder if it is not there.
3. Stop the application, leaving the database and the `backup` container running. On a new installation, start only those two:

   ```sh
   docker compose stop app
   docker compose up -d postgres backup
   ```

4. Replace the database with the dump:

   ```sh
   docker compose exec backup pg_restore --clean --if-exists --create --dbname=postgres /backups/photos-2026-11-10-0300.dump
   ```

5. Move photo numbers past the ones used since the dump. Browsers keep previews for a year by photo number, so a new photo must not get the number of one uploaded after the dump:

   ```sh
   docker compose exec backup psql -c "SELECT setval(pg_get_serial_sequence('photos', 'id'), nextval(pg_get_serial_sequence('photos', 'id')) + 1000000)"
   ```

   Do the same for the edits that the Lightroom plugin takes over, as each catalog remembers the number of the last one it took. A dump of 0.9.0 or older has no such table and the command answers that `folder_edits` does not exist: go on without it.

   ```sh
   docker compose exec backup psql -c "SELECT setval(pg_get_serial_sequence('folder_edits', 'id'), nextval(pg_get_serial_sequence('folder_edits', 'id')) + 1000000)"
   ```

6. If the dump was made before the installation got its [database role](#database-role), hand the restored database to it:

   ```sh
   docker compose run --rm --no-deps app magellanica-photos db-role-sql | docker compose exec -T postgres psql -U photos -d photos -v ON_ERROR_STOP=1
   ```

   It does no harm to a newer dump.

7. Start everything and queue new previews of all photos:

   ```sh
   docker compose up -d
   docker compose exec app magellanica-photos render-previews
   ```

Logins and passwords are those of the dump. The previews are made in the background, after any new photos, and the **Queue** section of the administration page shows how far they are. Until a photo has them, its tile stays empty. A photo whose original is missing shows as failed.

On TrueNAS, run the commands in the shell with `sudo docker exec` and the container name in place of `docker compose exec` and the service name (add `-i` where a command reads from a pipe), and take the names from `sudo docker ps -a`. Stop and start the application container with `sudo docker stop` and `sudo docker start`. In step 6 the application is stopped, so print the SQL from its image:

In the command, `<tag>` is the tag of the release you are moving to.

```sh
sudo docker run --rm ghcr.io/magellanica-app/magellanica-photos:<tag> magellanica-photos db-role-sql | sudo docker exec -i <postgres container> psql -U photos -d photos -v ON_ERROR_STOP=1
```

## Database role

The application does not start while the password in `DATABASE_URL`, or `MEDIA_TOKEN`, `TRANSCODER_TOKEN` or `ML_TOKEN`, still holds `change-me`, as the examples in this guide, written as `<change-me-app>`, do. Replace each with a value of your own. The password of the role is also set in the database: on an installation that exists, set the role's password in `psql` with `\password magellanica`, as in [Moving an existing installation](#moving-an-existing-installation), and not only in `.env`, which `POSTGRES_PASSWORD` and `APP_DB_PASSWORD` take effect from only when the database is first made.

The application signs in to PostgreSQL as `magellanica`, a role without SUPERUSER that owns the database, so that whoever takes over the application cannot run commands in the database's container. The superuser `photos` stays for the backups and for restoring. A new database gets the role by itself, from `APP_DB_PASSWORD`.

### Moving an existing installation

The init script runs only on a new database, so an installation made earlier moves once by hand. Make a [dump](#operations) first. The first command prints SQL that creates the role and hands it the database; it may run again at any time. The second sets the role's password: type the one for `APP_DB_PASSWORD` twice.

With a compose file: add `APP_DB_PASSWORD` and `MEDIA_TOKEN` to `.env`, set `IMAGE_TAG` there, if you have it, to the new release, take the new compose file and the new image (`docker compose pull app`, or `docker compose build app` where you build from source), and leave the running containers as they are until the end. In the folder of the image setup (add `-f deploy/compose.yaml` where you run from source):

```sh
docker compose run --rm --no-deps app magellanica-photos db-role-sql | docker compose exec -T postgres psql -U photos -d photos -v ON_ERROR_STOP=1
docker compose exec postgres psql -U photos -d photos -c '\password magellanica'
docker compose up -d
```

On TrueNAS: update the app, so that it runs an image that has the command, then in the shell, with the names from `sudo docker ps`:

```sh
sudo docker exec <app container> magellanica-photos db-role-sql | sudo docker exec -i <postgres container> psql -U photos -d photos -v ON_ERROR_STOP=1
sudo docker exec -it <postgres container> psql -U photos -d photos -c '\password magellanica'
```

Then edit the app's YAML: in `DATABASE_URL`, put `magellanica` and the new password in place of `photos` and the superuser's, and add `APP_DB_PASSWORD` and the `app_role` config as in [the YAML above](#running-on-truenas), for a database made anew later.

## Media service

The pictures and videos people give the application are read by libraries and tools with a long history of faults: libvips, libheif, LibRaw, ExifTool and FFmpeg. In the compose files and the TrueNAS YAML they run in a service of its own, `media`, from the same image. It has no network, no database, none of the application's settings and none of its folders. The application opens a file on a read-only mount, hands the open file over a Unix socket, and writes what comes back itself. A replica reads one file at a time in a process that ends with it.

The application needs `MEDIA_SOCKET`, `MEDIA_TOKEN`, and the library and the cache mounted a second time, read-only, at `LIBRARY_RO_DIR` and `CACHE_RO_DIR`, and the library folders at `FOLDERS_RO_DIR` if their own mount can be written; it does not start if those can be written. The service needs the same `MEDIA_SOCKET` and `MEDIA_TOKEN`, the volume of the socket read-only, a volume of its own at `/var/tmp` in each replica, and the user of the application. It runs without `init`. A dataset mounted inside the library or the cache is read-only on the second mount too with Docker 25 and Linux 5.12 or later.

While no replica is connected, uploads are kept and wait, the log of the application says so, and the people page, turning a photo and downloading a video without its metadata answer that the service is busy.

Starting a process for each file costs time. On an Intel N150 with `WORKERS` at 3, 3551 JPEG in a library folder were processed in 44 minutes with four replicas of 1.5 GB and in 30 minutes by the application itself; 34 RAW files took 135 s and 140 s. No process went over its limit and no RAW file fell back to its preview for want of memory. The peak of each replica (`memory.peak`) reached its limit. That figure includes cache the kernel can take back, and how much of it was cache was not measured.

With replicas of 1 GB (`MEDIA_MEMORY_LIMIT=1024M`) the same files were processed too, with no process over its limit: the JPEG in 48 minutes, with sampling of the memory running for part of it, and the RAW files in 139 s. Peaks reached 650 MiB after the JPEG and 899 MiB after the RAW files, which leaves little room for a larger sensor, so the default stays 1.5 GB. During the JPEG a processing replica held about 100 MiB of its own and up to 550 MiB of cache; one RAW file took 650 MiB of its own.

A replica ends every other process in its container after each file, apart from the [warm processes](#warm-processes) it keeps, and so a `docker exec` into it too. To watch its memory, read its control group on the host: `/sys/fs/cgroup` followed by the path in `/proc/<pid>/cgroup`, with the pid from `docker inspect -f '{{.State.Pid}}' <container>`.

Without `MEDIA_SOCKET` the application reads the files itself, as before, and says so in a warning when it starts.

### Warm processes

With the warm processes on, each replica keeps a warm ExifTool and a warm JPEG renderer, which forks a restricted process of its own for every file. The application asks them first: the warm ExifTool reads the metadata of every format, and the renderer makes the WebP previews of JPEG files. The ordinary process of a task does the rest, such as other formats and motion photos, and takes over whatever the warm processes did not answer. They are off by default.

On the N150 above with `WORKERS` at 3 and four replicas of 1.5 GB, 3551 JPEG were processed in 30 minutes and 34 RAW files in 123 s, with no process over its limit. Peaks of the replicas reached 826 to 1081 MiB, cache included; replicas of 1 GB were not tried this way. While it waits, a replica takes about 85 MiB instead of 30 (arm64).

An administrator turns them on and off on the administration page, under "Media service" ("Accelerated processing"). It takes effect without a restart: an idle replica at once, a busy one after its file. Keep the limit of `pids` on `media` that [the YAML below](#running-on-truenas) and the compose files have. At `LOG_LEVEL=debug` the log of the application says `fall back from` for each file the warm processes left to the ordinary one.

### Small machines

Each replica holds memory while it waits, about 30 MiB (arm64) without [warm processes](#warm-processes), which are best left off here, and needs room for the largest file it reads. Where that is too much, first run fewer of them: `WORKERS=1` and `MEDIA_REPLICAS=2` keep the isolation and one replica for what somebody waits for, such as turning a photo. A single replica works too, with `WORKERS=1`: processing waits for it without failing, but turning a photo, say, answers that the service is busy if the file being processed takes more than a few seconds more. Either imports more slowly.

The media service can also be turned off. **This removes the protection it gives.** A file made to exploit a fault in libvips, libheif, LibRaw, ExifTool or FFmpeg then runs with everything the application has: the database and its password, the originals, which it can change or delete, and the network. Such a file need not come from you: other users upload files, so do those who add to a shared album, and imports and library folders hold whatever was put there. Turn it off only if you accept that for all of them.

- With a compose file, set `MEDIA_SOCKET=` (nothing after the sign) and `MEDIA_REPLICAS=0` in `.env`, and run `docker compose up -d`. Keep `MEDIA_TOKEN` there: the compose file asks for it either way.
- On TrueNAS, remove `MEDIA_SOCKET`, `MEDIA_TOKEN`, `LIBRARY_RO_DIR`, `CACHE_RO_DIR` and `FOLDERS_RO_DIR` from `app`, its three volumes under `/data/ro` and the `media_socket` volume, and the `media` service with the top-level `media_socket`.

The application then does the decoding under its own limit, `MEMORY_LIMIT`. Allow 4 GB for large sensors (see [RAW photos](#raw-photos)); with less, lower `MAX_MEGAPIXELS` too. To turn the service on again, undo the change; the library needs no conversion.

### Moving an existing installation to the media service

An installation keeps working as it was until its compose file changes. First finish [Database role](#database-role) and [Container rights](#container-rights) if they are not done. Then, with a compose file, add `MEDIA_TOKEN` to `.env`, set `IMAGE_TAG` there, if you have it, to the new release, remove a `MEMORY_LIMIT` set there or lower it, take the new compose file and image, and run `docker compose up -d`. On TrueNAS, first move the app to the new release, as under [Updates](#updates), then edit its YAML to add what [the YAML below](#running-on-truenas) has for `media`: the four variables and three volumes of `app`, its lower memory limit, the `media` service and the `media_socket` volume.

## Container rights

The compose files and the TrueNAS YAML run the containers with `no-new-privileges`. The application also has a read-only file system and no capabilities: it writes into the library and the cache, and into a `/tmp` of 256 MiB kept in memory. Large temporary files go into `tmp` under the cache instead. An app installed earlier gets none of this until you copy the lines into its YAML; the application runs either way.

## Building on another machine

Instead of building on the NAS, you can build the image elsewhere and copy it over. `make image` builds for `linux/amd64`; for an ARM NAS, run `make image PLATFORM=linux/arm64`:

```sh
make image
docker save magellanica-photos:latest | ssh <nas> docker load
```

On the NAS, start it without `--build`:

```sh
docker compose -f deploy/compose.yaml up -d
```

A build for an architecture other than the machine's own, such as `linux/amd64` on an Apple Silicon Mac, runs under emulation and is noticeably slower.

## Checking an image

The images published after 0.8.3 carry a signed [attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations) that says the workflow of this repository built them. With the [GitHub CLI](https://cli.github.com), signed in:

```sh
gh attestation verify oci://ghcr.io/magellanica-app/magellanica-photos:<tag> --repo magellanica-app/magellanica-photos
```

For the transcoder, add `-transcoder` to the name of the image.

## Running from an image

`deploy/compose.image.yaml` needs only the image, so the NAS does not need the source code. The application serves [HTTPS itself](#https-from-the-application) on port 10304, as port 443 is often taken, for example by the TrueNAS web interface. Open it at `https://<address>:10304/`. Plain HTTP is published to the NAS itself only, on `127.0.0.1:10303`.

The application refuses a request that changes data and comes from another origin. Where browsers reach it over plain HTTP through a reverse proxy of your own, the proxy must pass the request's `Host` header on (nginx needs `proxy_set_header Host $http_host;`): such a browser tells the origin only in `Origin`, which has to match `Host`, or every sign-in answers "requests from other sites are refused". Caddy passes it on by itself, and over HTTPS browsers say the origin in a way that needs no `Host`.

Every answer carries a `Content-Security-Policy` that lets a page run and load only what the application serves, and the map's tiles from `tile.openstreetmap.org`, together with `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY` and `Referrer-Policy: strict-origin-when-cross-origin`. The application sets them itself, so a proxy in front needs nothing for them, and one that adds scripts of its own to the pages, such as Cloudflare's Rocket Loader or Web Analytics, finds them blocked. The application sends no `Strict-Transport-Security`; set it where HTTPS ends, if the name is only ever reached over HTTPS.

The Map page draws its tiles in the browser from `tile.openstreetmap.org`, so OpenStreetMap's servers see the IP address of whoever opens the page, the area they look at, and the address of your site (the `Referer`, shortened to the origin). They never see which photos are there: the photos' coordinates and previews stay on your server. The page asks for tiles only once the server has said there are located photos to show, so a server whose administrator hid locations, or a library without any, sends nothing there. The page says so under its title. A server that must not reach OpenStreetMap at all has no setting for it yet.

This file uses Compose `configs` with `content`, which needs Docker Compose 2.23 or later.

It uses the image that CI publishes to `ghcr.io/magellanica-app/magellanica-photos`, for `linux/amd64` and `linux/arm64`; Docker picks the one for the NAS. The `arm64` image has not been tried on an ARM NAS yet. The tags are:

- `latest`, the newest build of `master`;
- `sha-<commit>`, for example `sha-6593702`, which never changes;
- `X.Y.Z`, for example `0.1.0`, a release, which never changes;
- `X.Y`, the newest release of that minor version.

The transcoder, which makes H.264 copies of videos on the graphics as described in [Video copies](#video-copies), has an image of its own for each maker of graphics, `ghcr.io/magellanica-app/magellanica-photos-transcoder`, built by hand for `linux/amd64` only. The tags are `latest-intel` and `latest-amd`, moved when they are built from `master`, and `X.Y.Z-intel` and `X.Y.Z-amd` for a release.

Release notes are on the GitHub releases page and in `CHANGELOG.md`.

Copy `deploy/compose.image.yaml` to a folder on the NAS as `docker-compose.yml`. Next to it, create a `.env` file with `POSTGRES_PASSWORD`, `APP_DB_PASSWORD`, `MEDIA_TOKEN` and any of the other variables from [First start](#first-start). `HTTPS_PORT` is `10304` by default here.

Prepare the folders as described there.

Run these commands from that folder:

```sh
docker compose up -d
docker compose exec app magellanica-photos create-admin admin
```

The Compose file runs the release it came with. To run another release or build, set `IMAGE_TAG=X.Y.Z`, `IMAGE_TAG=sha-<commit>` or `IMAGE_TAG=latest`, every push to `master`, in `.env`. To move to a newer one, follow [Updating](#updating).

### Video copies

Phones record HEVC, which some browsers cannot play: the viewer then shows the poster and offers the download. With graphics that encode H.264, the application can make an H.264 copy that every browser plays, with the shorter side at 1080 and HDR tone mapped to SDR. The graphics handle decoding, scaling and encoding. Intel also tone maps HDR on the graphics, while AMD tone maps the scaled frames on the CPU. The copy goes into the cache next to the previews, at about a seventh of the original's size. On the N150 a minute of 4K HDR from an iPhone takes about 32 seconds, as measured in the [benchmark](benchmark.md#video-results). Copies are made for HEVC, VP9 and AV1 videos, for HDR videos in H.264, which Firefox shows grey, and for the motion of motion photos and Live Photos; other H.264 videos need none.

The copies are made by the transcoder, a service next to the application whose image carries the drivers for the graphics:

| Image | Graphics |
|---|---|
| `ghcr.io/magellanica-app/magellanica-photos-transcoder:latest-intel` | Intel, with Intel's iHD driver and OpenCL runtime |
| `ghcr.io/magellanica-app/magellanica-photos-transcoder:latest-amd` | AMD, with Mesa's radeonsi driver |

The transcoder reads the videos from the library and the cache, and writes the copies into the cache, at the same paths as the application. It runs as the same user, as it writes into files the application made, and it needs the render node of the graphics and the group that may open it:

1. Find the group of the render node on the NAS: `stat -c %g /dev/dri/renderD128`.
2. Choose a token, such as the output of `openssl rand -hex 32`.
3. Add the transcoder to the compose file, with the image for your graphics, the group from step 1 and the token, and give the application its address and the same token:

   ```yaml
   services:
     app:
       networks: [default, transcoder]
       environment:
         TRANSCODER_URL: http://transcoder:8091
         TRANSCODER_TOKEN: <change-me>

     transcoder:
       image: ghcr.io/magellanica-app/magellanica-photos-transcoder:latest-intel
       restart: unless-stopped
       cap_drop: [ALL]
       security_opt: ['no-new-privileges:true']
       networks: [transcoder]
       environment:
         TRANSCODER_TOKEN: <change-me>
       devices:
         - /dev/dri/renderD128:/dev/dri/renderD128
       group_add:
         - '107'
       volumes:
         - ${LIBRARY_DIR:-./data/library}:/data/library:ro
         - ${FOLDERS_DIR:-./data/folders}:/data/folders:ro
         - ${CACHE_DIR:-./data/cache}:/data/cache

   networks:
     transcoder:
       internal: true
   ```

   Give the transcoder the same `user:` as the application, if it has one, and the same folders. Its port is not published: only the application calls it. It reads videos itself, without the isolation of the media service, so it is on a network with no way out. A transcoder added before needs the same `networks` lines.

4. After `docker compose up -d`, the transcoder's log says `graphics can make H.264 copies`, with the driver, or why they cannot. The application asks it every 30 seconds; its log and the administration page, under **Videos**, say whether copies can be made.

The setting there decides when copies are made. **When someone plays the video**, the default, makes the copy of a video the first time someone starts it and the browser asks for it; until then the original plays where the browser can, and otherwise the viewer waits for the copy. **After upload** makes copies in the background as videos come in, and of the videos uploaded before. Either way, copies are made one at a time, and a video someone is waiting for goes first. Turning copies off keeps the ones already made. While the transcoder is stopped, no copies are made and none fail; those that waited for it are made when it is back, on upload, or the next time someone plays the video.

After upgrading an AMD transcoder, retry the copies that the old version marked as failed. In PostgreSQL, run the statement below. It resets every failed copy, those of motion and Live Photos included. Start playback again in **When someone plays the video** mode. To queue the reset copies in the background, switch to **When someone plays the video**, save, then switch back to **After upload** and save.

```sql
UPDATE photos SET video_copy = NULL WHERE video_copy = 'failed';
```

The transcoder's settings:

| Variable | Default | Purpose |
|---|---|---|
| `TRANSCODER_TOKEN` | required | Bearer token the application sends |
| `VAAPI_DEVICE` | `/dev/dri/renderD128` | Render node of the graphics |
| `LIBRARY_DIR`, `FOLDERS_DIR`, `CACHE_DIR` | `/data/library`, `/data/folders`, `/data/cache` | The application's folders, at the same paths as in its container. The library folders are read only |
| `TRANSCODER_ADDR` | `:8091` | Address it listens on |
| `LOG_LEVEL`, `LOG_FORMAT` | `info`, `text` | As for the application |

## Running on TrueNAS

On TrueNAS, the setup from [Running from an image](#running-from-an-image) runs as a custom app, with one difference: TrueNAS does not read a `.env` file, so the values go into the YAML itself.

Both containers run as the TrueNAS `apps` user and group, UID and GID 568. For H.264 copies of videos, add the transcoder as described [below](#video-copies-on-truenas). Create a dataset for the application, and inside it a dataset or folder for each of `library`, `cache`, `import`, `postgres`, `backups` and `tls`, and, to read a share where it is, [library folders](#library-folders) under `folders` or a dataset you mount there. Separate datasets for `library` and `backups` can be snapshotted on their own, as described in [Backups](#backups). In **Datasets**, select the parent dataset and choose **Edit** on the **Permissions** card. Set the owner and the owning group to `apps`, give `owner@` full control and `group@` modify, and apply the permissions to the child datasets. The application only reads `import` and, by default, `folders`, so files copied there by other users need to be readable by `apps`.

In **Apps**, choose **Discover Apps**, then **Install via YAML** from the menu, and paste this, with your paths and password:

```yaml
services:
  postgres:
    image: pgvector/pgvector:pg18-trixie
    restart: unless-stopped
    user: '568:568'
    cap_drop: [ALL]
    security_opt: ['no-new-privileges:true']
    environment:
      POSTGRES_USER: photos
      POSTGRES_DB: photos
      POSTGRES_PASSWORD: <change-me>
      APP_DB_PASSWORD: <change-me-app>
      PGDATA: /var/lib/postgresql/data/pgdata
    command: [postgres, -c, shared_buffers=1GB, -c, effective_cache_size=4GB]
    volumes:
      - /mnt/pool/magellanica/postgres:/var/lib/postgresql/data
    configs:
      - source: app_role
        target: /docker-entrypoint-initdb.d/app-role.sql
    healthcheck:
      test: [CMD-SHELL, pg_isready -U photos -d photos]
      interval: 15s
      timeout: 30s
      retries: 20
      start_period: 60s

  app:
    image: ghcr.io/magellanica-app/magellanica-photos:0.9.0
    restart: unless-stopped
    user: '568:568'
    read_only: true
    tmpfs:
      - /tmp:size=256m
    # Unhealthy when the server does not answer or has no database. The first start after an
    # update may spend minutes on migrations. An image without the command counts as healthy.
    healthcheck:
      test: ['CMD-SHELL', 'magellanica-photos healthcheck; [ $$? != 1 ]']
      interval: 30s
      timeout: 10s
      retries: 3
      start_period: 10m
    cap_drop: [ALL]
    security_opt: ['no-new-privileges:true']
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      DATABASE_URL: postgres://magellanica:<change-me-app>@postgres:5432/photos
      WORKERS: 3
      IMPORT_STABLE_SECONDS: 60
      LOG_LEVEL: info
      MEDIA_SOCKET: /run/media/socket
      MEDIA_TOKEN: <change-me-media-token>
      LIBRARY_RO_DIR: /data/ro/library
      CACHE_RO_DIR: /data/ro/cache
      FOLDERS_RO_DIR: /data/ro/folders
      HTTPS_ADDR: ':8443'
      TLS_DIR: /data/tls
    ports:
      - '10304:8443'
      # Plain HTTP for this machine alone, such as for a tunnel or a proxy.
      - '127.0.0.1:10303:8080'
    logging:
      driver: json-file
      options:
        max-size: 10m
        max-file: '5'
    volumes:
      - /mnt/pool/magellanica/library:/data/library
      - /mnt/pool/magellanica/cache:/data/cache
      - /mnt/pool/magellanica/import:/data/import:ro
      - /mnt/pool/magellanica/folders:/data/folders:ro
      - /mnt/pool/magellanica/library:/data/ro/library:ro
      - /mnt/pool/magellanica/cache:/data/ro/cache:ro
      - /mnt/pool/magellanica/folders:/data/ro/folders:ro
      - media_socket:/run/media
      # The certificate and its private key. Keep it: phones remember the certificate.
      - /mnt/pool/magellanica/tls:/data/tls
    deploy:
      resources:
        limits:
          memory: 1G

  media:
    image: ghcr.io/magellanica-app/magellanica-photos:0.9.0
    command: [magellanica-photos, media]
    restart: unless-stopped
    user: '568:568'
    read_only: true
    cap_drop: [ALL]
    security_opt: ['no-new-privileges:true']
    network_mode: none
    depends_on:
      - app
    environment:
      MEDIA_SOCKET: /run/media/socket
      MEDIA_TOKEN: <change-me-media-token>
    logging:
      driver: json-file
      options:
        max-size: 10m
        max-file: '5'
    volumes:
      - media_socket:/run/media:ro
      - /var/tmp
    deploy:
      replicas: 4
      resources:
        limits:
          memory: 1536M
          pids: 512

  backup:
    image: postgres:18
    restart: unless-stopped
    user: '568:568'
    cap_drop: [ALL]
    security_opt: ['no-new-privileges:true']
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      PGHOST: postgres
      PGUSER: photos
      PGDATABASE: photos
      PGPASSWORD: <change-me>
      BACKUP_TIME: '03:00'
      BACKUP_KEEP: 14
      TZ: Europe/Moscow
    volumes:
      - /mnt/pool/magellanica/backups:/backups
      # An empty directory on the database's disk, which the backup service measures.
      # It gives no access to the database files.
      - /mnt/pool/magellanica/postgres/space-probe:/pgspace:ro
    entrypoint: [sh, -c]
    command:
      - |
        trap 'exit 0' TERM INT
        # A dump holds password hashes, link tokens and places: for its owner alone.
        umask 077
        case "$$BACKUP_KEEP" in
          ''|*[!0-9]*) keep=0 ;;
          *) keep=$$BACKUP_KEEP ;;
        esac
        [ "$$keep" -ge 1 ] || { echo "backup: BACKUP_KEEP must be 1 or more, not '$$BACKUP_KEEP'" >&2; sleep 60; exit 1; }
        # Any date without a clock change will do: only the hours and minutes are read.
        at=$$(date -d "2000-06-01 $$BACKUP_TIME" +%H%M) || { sleep 60; exit 1; }
        echo "backup: every day at $$BACKUP_TIME $$TZ, keeping $$keep dumps"
        floor=$$(numfmt --from=iec "$$(echo "$${DISK_RESERVE:-0}" | tr a-z A-Z)" 2>/dev/null) || floor=0
        query() { psql -qAtX -v ON_ERROR_STOP=1 -c "$$1" 2>/dev/null; }
        # Tells the application the free space of a volume it does not mount. It fails
        # harmlessly until the application has made the table.
        report() {
          set -- "$$1" "$$2" "$$3" $$(stat -f -c '%a %b %S' "$$2") "$$(stat -c %d "$$2")"
          query "INSERT INTO volume_reports (component, device, free_bytes, total_bytes, reported_at, skipped_at)
            VALUES ('$$1', '$$7', $$(($$4 * $$6)), $$(($$5 * $$6)), now(), $$3)
            ON CONFLICT (component) DO UPDATE SET device = excluded.device, free_bytes = excluded.free_bytes,
            total_bytes = excluded.total_bytes, reported_at = now(), skipped_at = excluded.skipped_at" >/dev/null || true
        }
        # Whether a dump as large as the last one still leaves the reserve free.
        room() {
          reserve=$$(query 'SELECT reserve_bytes FROM storage_settings') || reserve=0
          [ "$${reserve:-0}" -gt "$$floor" ] || reserve=$$floor
          set -- $$(stat -f -c '%a %S' /backups)
          last=$$(ls -1 /backups/photos-*.dump 2>/dev/null | tail -n 1)
          size=0
          [ -z "$$last" ] || size=$$(stat -c %s "$$last")
          [ $$(($$1 * $$2 - size)) -ge "$$reserve" ]
        }
        newest() { ls -1 /backups/photos-*.dump 2>/dev/null | tail -n 1; }
        # Whether there is no dump since the last time one was due. Names hold the local time,
        # so this also works across a change of the clocks, and makes up for a night the
        # machine was off or the dump failed.
        due() {
          day=$$(date +%F)
          [ "$$(date +%H%M)" -ge "$$at" ] || day=$$(date -d "$$day 12:00 yesterday" +%F)
          last=$$(newest)
          [ -z "$$last" ] && return 0
          [ "$$(printf '%s\n' "$$last" "/backups/photos-$$day-$$at.dump" | LC_ALL=C sort | head -n 1)" = "$$last" ] &&
            [ "$$last" != "/backups/photos-$$day-$$at.dump" ]
        }
        dump() {
          # A database without users is new or has lost its files: its dumps must not
          # push out the good ones.
          if ! users=$$(query 'SELECT count(*) FROM users'); then
            # Said once, as this is tried every minute.
            [ -n "$$unreadable" ] || echo "backup: no dump, the database cannot be read: $$(psql -qAtX -c 'SELECT count(*) FROM users' 2>&1 | head -n 1)" >&2
            unreadable=1
            return 0
          fi
          unreadable=
          [ "$$users" -gt 0 ] || return 0
          # A database being restored is not whole yet.
          [ "$$(query "SELECT count(*) FROM pg_stat_activity WHERE application_name = 'pg_restore'")" = 0 ] || return 0
          name=photos-$$(date +%Y-%m-%d-%H%M).dump
          if pg_dump --format=custom --file=/backups/.partial &&
            pg_restore --list /backups/.partial | grep -q 'TABLE DATA public photos '; then
            mv /backups/.partial "/backups/$$name"
            echo "backup: wrote $$name, $$(du -h "/backups/$$name" | cut -f1)"
            ls -1 /backups/photos-*.dump | head -n -"$$keep" | grep -vx "/backups/$$name" | xargs -r rm -v
          else
            echo "backup: the dump failed, trying again in an hour" >&2
            rm -f /backups/.partial
            retry=$$(($$(date +%s) + 3600))
          fi
        }
        # Tells the application which dump is the latest.
        report_dump() {
          last=$$(newest)
          values='NULL, NULL'
          [ -z "$$last" ] || values="to_timestamp($$(stat -c %Y "$$last")), $$(stat -c %s "$$last")"
          query "UPDATE volume_reports SET (last_dump_at, last_dump_bytes) = ($$values), dump_reported_at = now()
            WHERE component = 'backup'" >/dev/null || true
        }
        retry=0
        unreadable=
        # A dump that waits for room is kept in the database, so a restart does not forget it.
        waiting=$$(query "SELECT extract(epoch FROM skipped_at)::bigint FROM volume_reports WHERE component = 'backup'") || waiting=
        while true; do
          if due && [ "$$(date +%s)" -ge "$$retry" ]; then
            if room; then
              waiting=
              dump
            elif [ -z "$$waiting" ]; then
              waiting=$$(date +%s)
              echo "backup: not enough free disk space, the dump waits for room" >&2
            fi
          fi
          skipped=NULL
          [ -z "$$waiting" ] || skipped="to_timestamp($$waiting)"
          report backup /backups "$$skipped"
        report_dump
          [ ! -d /pgspace ] || report database /pgspace NULL
          sleep 60 & wait $$!
        done

volumes:
  media_socket:

configs:
  app_role:
    content: |
      \getenv app_password APP_DB_PASSWORD
      CREATE ROLE magellanica LOGIN PASSWORD :'app_password';
      ALTER DATABASE :"DBNAME" OWNER TO magellanica;
      CREATE EXTENSION vector;
```

Open `https://<address of the NAS>:10304`. The application makes a self-signed certificate on its first start, so browsers warn once. It names `localhost` only and lasts ten years, so trusting it does not stop the warning at the address of the NAS, and Apple's systems refuse a certificate that lasts so long. To be rid of the warning, use [a certificate of your own](#a-certificate-of-your-own). Do not copy `server.pem` from the `tls` dataset elsewhere: it also holds the private key. Pair phones from a page opened over this address, so that the QR code carries the certificate's fingerprint. To use a certificate of your own, mount it and set `TLS_CERT_FILE` and `TLS_KEY_FILE` instead of `TLS_DIR`.

An app installed from an earlier YAML, with Caddy or with plain HTTP, changes over when you edit its YAML to this one:

1. Make the `tls` dataset, owned by `apps`, and make sure the image is one that knows `HTTPS_ADDR`.
2. Add the two variables, the port and the volume to `app`, and remove the `caddy` service and the `caddyfile` config. The `caddy` dataset is then no longer used.
3. Log in again, as the certificate is new. Sync apps that use WebDAV need their setting that accepts a self-signed certificate.
4. Pair phones again: the Magellanica Sync apps do not send anything over plain HTTP.

To keep plain HTTP for browsers on the home network, publish `'10303:8080'` instead of `'127.0.0.1:10303:8080'`, and set `COOKIE_INSECURE: 'true'` if you sign in over it. Passwords then cross the network unencrypted.

`MEDIA_TOKEN` appears twice with the same value, such as the output of `openssl rand -hex 32`. See [Media service](#media-service).

There are two passwords. That of the database superuser appears twice, in `POSTGRES_PASSWORD` and `PGPASSWORD`, and both must match. That of the application's [role](#database-role) appears in `APP_DB_PASSWORD` and in `DATABASE_URL`, and must be another one. An app installed from an earlier YAML first follows [Moving an existing installation](#moving-an-existing-installation). Set `TZ` to your time zone for the nightly dump at `BACKUP_TIME`. In the `backup` script, `$$` stands for `$`, as Compose would otherwise fill in the variables itself. Use only URL-safe characters.

### Video copies on TrueNAS

To make H.264 copies as described in [Video copies](#video-copies), add two lines to the `environment` of `app` in the YAML:

```yaml
      TRANSCODER_URL: http://transcoder:8091
      TRANSCODER_TOKEN: <change-me-too>
```

give `app` the line `networks: [default, transcoder]`, add at the top level of the YAML a `networks` section holding `transcoder` with `internal: true`, and add the transcoder under `services`, with the image for your graphics, the group of the render node from `stat -c %g /dev/dri/renderD128`, the same token and the datasets of the application:

```yaml
  transcoder:
    image: ghcr.io/magellanica-app/magellanica-photos-transcoder:latest-intel
    restart: unless-stopped
    user: '568:568'
    cap_drop: [ALL]
    security_opt: ['no-new-privileges:true']
    networks: [transcoder]
    group_add:
      - '107'
    devices:
      - /dev/dri/renderD128:/dev/dri/renderD128
    environment:
      TRANSCODER_TOKEN: <change-me-too>
    volumes:
      - /mnt/pool/magellanica/library:/data/library:ro
      - /mnt/pool/magellanica/folders:/data/folders:ro
      - /mnt/pool/magellanica/cache:/data/cache
```

If the transcoder cannot open the files, because a path differs from the application's or it runs as another user, no copies are made and none fail: the administration page shows the reason under **Videos**.

Create the first administrator from the TrueNAS shell. Docker names the container after the app, so look it up first:

```sh
sudo docker ps --format '{{.Names}}' | grep app
sudo docker exec -it <container> magellanica-photos create-admin admin
```

### Updates

The YAML below names a release, so TrueNAS shows no update: to move to a new release, change the tag in **Edit**, in `app`, `media` and, if it is there, `ml`. With `latest` instead, the newest build of `master`, TrueNAS shows **Update** on the app when the image in the registry differs. Either way the new image recreates the containers, and migrations run on start.

Before updating, note the version on the sign-in page, and dump the database in the TrueNAS shell, with the name of the `backup` container from `sudo docker ps`:

```sh
sudo docker exec <backup container> pg_dump --format=custom --file=/backups/before-update.dump
```

Then read [the changelog](../CHANGELOG.md). `latest` also includes what is under "Unreleased". After the update, the sign-in page shows the version. To [go back](#going-back):

1. Stop the application container with `sudo docker stop`.
2. Follow [Restoring](#restoring) with that dump up to step 6. Leave out step 7 for now: it would start the newer version, which would upgrade the database again.
3. In **Edit**, set the old version's tag in both `app` and `media`, as under [Going back](#going-back), and save. This starts the application.
4. Queue new previews: `sudo docker exec <app container> magellanica-photos render-previews`.

The check needs **Check for image updates** turned on in the **Apps** settings. It runs once a day and when the Docker service starts. To check right away, run this in the TrueNAS shell and then reload the Apps page:

```sh
sudo midclt call app.image.op.check_update
```

On newer TrueNAS releases the method is `app.image.check_update`.

Since stage 7 the database needs the `vector` extension, and the `postgres` service uses `pgvector/pgvector:pg18-trixie` instead of `postgres:18`. Before updating an installation from an older YAML, change that line in **Edit**. Both images are PostgreSQL 18 on the same Debian release, so the existing database starts as it is. Without the change the application stops at start with an error about the `vector` extension. The `backup` service stays on `postgres:18`.
