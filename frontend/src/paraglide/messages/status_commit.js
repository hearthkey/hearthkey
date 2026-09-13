/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Status_CommitInputs */

const en_status_commit = /** @type {(inputs: Status_CommitInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Commit`)
};

const en_xa2_status_commit = /** @type {(inputs: Status_CommitInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çòɱɱìť ъеz]`)
};

/**
* | output |
* | --- |
* | "Commit" |
*
* @param {Status_CommitInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_commit = /** @type {((inputs?: Status_CommitInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_CommitInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_commit(inputs)
	return en_status_commit(inputs)
});