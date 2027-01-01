import type { ItemDetail, ItemVersion } from "./api";
import {
  addressFieldName,
  allAddressKey,
  apiCredentialFieldName,
  cardFieldName,
  databaseFieldName,
  identityFieldName,
  serverFieldName,
  softwareLicenseFieldName,
} from "./util";

// VersionRow is one value a version of an item holds; concealed values are secrets, hidden until revealed.
export interface VersionRow {
  name: string;
  value: string;
  concealed: boolean;
}

// buildVersionRows lists what a version of an item holds, in the order the item's details show it, leaving out empty values.
export function buildVersionRows(detail: ItemDetail): VersionRow[] {
  const rows: VersionRow[] = [];
  const add = (name: string, value: string | undefined, concealed = false) => {
    if (value) rows.push({ name, value, concealed });
  };
  const addAddress = (address: Record<(typeof allAddressKey)[number], string>) => {
    for (const key of allAddressKey) add(addressFieldName[key], address[key]);
  };
  add("Title", detail.title);
  const card = detail.card;
  if (card) {
    add(cardFieldName.cardholder, card.cardholder);
    add(cardFieldName.type, card.type);
    add(cardFieldName.number, card.number, true);
    add(cardFieldName.expiry, card.expiry);
    add(cardFieldName.securityCode, card.securityCode, true);
    add(cardFieldName.pin, card.pin, true);
    addAddress(card);
    add(cardFieldName.billingAddress, card.billingAddress);
  }
  const identity = detail.identity;
  if (identity) {
    add(identityFieldName.firstName, identity.firstName);
    add(identityFieldName.middleName, identity.middleName);
    add(identityFieldName.lastName, identity.lastName);
    add(identityFieldName.birthDate, identity.birthDate);
    add(identityFieldName.email, identity.email);
    add(identityFieldName.phone, identity.phone);
    addAddress(identity);
    add(identityFieldName.address, identity.address);
    add(identityFieldName.passportNumber, identity.passportNumber, true);
    add(identityFieldName.driversLicenseNumber, identity.driversLicenseNumber, true);
    add(identityFieldName.nationalIdNumber, identity.nationalIdNumber, true);
  }
  const credential = detail.apiCredential;
  if (credential) {
    add(apiCredentialFieldName.service, credential.service);
    add(apiCredentialFieldName.keyId, credential.keyId);
    add(apiCredentialFieldName.secret, credential.secret, true);
    add(apiCredentialFieldName.host, credential.host);
    add(apiCredentialFieldName.expiry, credential.expiry);
  }
  if (detail.address) addAddress(detail.address);
  const license = detail.softwareLicense;
  if (license) {
    add(softwareLicenseFieldName.product, license.product);
    add(softwareLicenseFieldName.version, license.version);
    add(softwareLicenseFieldName.licenseKey, license.licenseKey, true);
    add(softwareLicenseFieldName.licensedTo, license.licensedTo);
    add(softwareLicenseFieldName.email, license.email);
    add(softwareLicenseFieldName.purchaseDate, license.purchaseDate);
    add(softwareLicenseFieldName.downloadUrl, license.downloadUrl);
  }
  if (detail.server) {
    add(serverFieldName.host, detail.server.host);
    add(serverFieldName.port, detail.server.port);
  }
  const database = detail.database;
  if (database) {
    add(databaseFieldName.engine, database.engineName);
    add(databaseFieldName.host, database.host);
    add(databaseFieldName.port, database.port);
    add(databaseFieldName.name, database.name);
    add(databaseFieldName.options, database.options);
  }
  add("Username", detail.username);
  add("Password", detail.password, true);
  for (const link of detail.urls) add("Website", link);
  add("One-time code setup key", detail.oneTimePassword, true);
  for (const field of detail.fields) add(field.name, field.value, field.concealed);
  add("Notes", detail.notes);
  return rows;
}

// formatVersionTime is when a version was saved, in the user's time zone, such as "Dec 29, 2026, 10:04 AM".
export function formatVersionTime(updatedAt: string): string {
  const date = new Date(updatedAt);
  if (Number.isNaN(date.getTime())) return updatedAt;
  return date.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

// describeVersionChanges says what a version changed from the one before it, as a version's line in the history.
export function describeVersionChanges(version: ItemVersion, isOldest: boolean): string {
  if (version.isDeleted) return "Deleted";
  if (version.isUnavailable) return "Saved with a vault key you don't have";
  if (version.changedFields.length > 0) return `Changed ${version.changedFields.join(", ")}`;
  return isOldest ? "Oldest version kept" : "No changes to fields";
}
